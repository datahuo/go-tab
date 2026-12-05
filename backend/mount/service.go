package mount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"gorm.io/gorm"
)

var (
	ErrNotFound = errors.New("数据挂载不存在")
	ErrConflict = errors.New("数据挂载名称已存在")
)

// ServiceOptions 控制只读预览的资源边界。
type ServiceOptions struct {
	MaxRows          int
	Timeout          time.Duration
	EngineRegistry   *EngineRegistry
	ReadOnlyExecutor database.ReadOnlyExecutor
}

// Service 实现数据挂载业务，不依赖 Gin，便于独立测试和复用。
type Service struct {
	db       *gorm.DB
	registry *EngineRegistry
	maxRows  int
	timeout  time.Duration
	readOnly database.ReadOnlyExecutor
}

func NewService(db *gorm.DB, options ServiceOptions) (*Service, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	if options.EngineRegistry == nil {
		return nil, errors.New("表格引擎注册表未初始化")
	}
	if options.MaxRows == 0 {
		options.MaxRows = 1000
	}
	if options.MaxRows < 1 || options.MaxRows > 10000 {
		return nil, errors.New("查询最大行数必须在 1–10000 之间")
	}
	if options.Timeout == 0 {
		options.Timeout = 10 * time.Second
	}
	if options.Timeout <= 0 {
		return nil, errors.New("查询超时时间必须大于 0")
	}
	readOnly := options.ReadOnlyExecutor
	if readOnly == nil {
		readOnly = database.SQLiteReadOnly
	}
	return &Service{db: db, registry: options.EngineRegistry, maxRows: options.MaxRows, timeout: options.Timeout, readOnly: readOnly}, nil
}

// Engines 返回当前产品实际装配的表格引擎。
func (s *Service) Engines() []EngineInfo {
	return s.registry.Engines()
}

func (s *Service) Create(request WriteRequest) (View, error) {
	normalized, err := normalizeWrite(request, s.registry)
	if err != nil {
		return View{}, err
	}
	params, err := json.Marshal(normalized.Params)
	if err != nil {
		return View{}, fmt.Errorf("序列化参数失败: %w", err)
	}
	model := DataMount{
		Name:        normalized.Name,
		Description: normalized.Description,
		Engine:      normalized.Engine,
		SQL:         normalized.SQL,
		Params:      string(params),
		Config:      string(normalized.Config),
	}
	if err := s.db.Create(&model).Error; err != nil {
		if isUniqueConstraint(err) {
			return View{}, ErrConflict
		}
		return View{}, fmt.Errorf("创建数据挂载失败: %w", err)
	}
	return model.view()
}

func (s *Service) Update(id uint, request WriteRequest) (View, error) {
	if id == 0 {
		return View{}, ErrNotFound
	}
	normalized, err := normalizeWrite(request, s.registry)
	if err != nil {
		return View{}, err
	}
	params, err := json.Marshal(normalized.Params)
	if err != nil {
		return View{}, fmt.Errorf("序列化参数失败: %w", err)
	}
	result := s.db.Model(&DataMount{}).Where("id = ?", id).Updates(map[string]any{
		"name":        normalized.Name,
		"description": normalized.Description,
		"engine":      normalized.Engine,
		"sql":         normalized.SQL,
		"params":      string(params),
		"config":      string(normalized.Config),
	})
	if result.Error != nil {
		if isUniqueConstraint(result.Error) {
			return View{}, ErrConflict
		}
		return View{}, fmt.Errorf("更新数据挂载失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return View{}, ErrNotFound
	}
	return s.Get(id)
}

func (s *Service) Get(id uint) (View, error) {
	if id == 0 {
		return View{}, ErrNotFound
	}
	var model DataMount
	if err := s.db.First(&model, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return View{}, ErrNotFound
		}
		return View{}, fmt.Errorf("读取数据挂载失败: %w", err)
	}
	return model.view()
}

func (s *Service) List(engine string) ([]View, error) {
	engine = strings.TrimSpace(engine)
	if engine != "" && !s.registry.Has(engine) {
		return nil, invalid("不支持的表格引擎：%s", engine)
	}
	query := s.db.Order("updated_at DESC, id DESC")
	if engine != "" {
		query = query.Where("engine = ?", engine)
	}
	var models []DataMount
	if err := query.Find(&models).Error; err != nil {
		return nil, fmt.Errorf("读取数据挂载列表失败: %w", err)
	}
	views := make([]View, 0, len(models))
	for _, model := range models {
		view, err := model.view()
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *Service) Delete(id uint) error {
	if id == 0 {
		return ErrNotFound
	}
	result := s.db.Delete(&DataMount{}, id)
	if result.Error != nil {
		return fmt.Errorf("删除数据挂载失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) Query(id uint, overrides map[string]any) (QueryResult, error) {
	model, err := s.findModel(id)
	if err != nil {
		return QueryResult{}, err
	}
	sql, err := normalizeSQL(model.SQL)
	if err != nil {
		return QueryResult{}, err
	}
	var defaults map[string]any
	if err := json.Unmarshal([]byte(model.Params), &defaults); err != nil {
		return QueryResult{}, fmt.Errorf("读取挂载参数失败: %w", err)
	}
	merged := make(map[string]any, len(defaults)+len(overrides))
	for key, value := range defaults {
		merged[key] = value
	}
	for key, value := range overrides {
		merged[key] = value
	}
	params, err := normalizeParams(merged)
	if err != nil {
		return QueryResult{}, err
	}

	boundSQL, args, err := bindNamedParams(sql, params)
	if err != nil {
		return QueryResult{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	result := QueryResult{
		Columns: make([]ResultColumn, 0),
		Rows:    make([]map[string]any, 0),
	}
	query := "SELECT __go_tab_result.* FROM (" + boundSQL + ") AS __go_tab_result LIMIT " + strconv.Itoa(s.maxRows+1)
	err = s.readOnly(ctx, s.db, func(tx *gorm.DB) error {
		rows, err := tx.Raw(query, args...).Rows()
		if err != nil {
			return fmt.Errorf("执行查询失败: %w", err)
		}
		defer rows.Close()

		names, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("读取查询列失败: %w", err)
		}
		types, err := rows.ColumnTypes()
		if err != nil {
			return fmt.Errorf("读取查询列类型失败: %w", err)
		}
		seen := make(map[string]struct{}, len(names))
		for i, name := range names {
			if _, exists := seen[name]; exists {
				return fmt.Errorf("查询结果包含重复列名：%s", name)
			}
			seen[name] = struct{}{}
			columnType := "text"
			if i < len(types) {
				columnType = resultColumnType(types[i].DatabaseTypeName())
			}
			result.Columns = append(result.Columns, ResultColumn{Field: name, Title: name, Type: columnType})
		}

		for rows.Next() {
			values := make([]any, len(names))
			pointers := make([]any, len(names))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				return fmt.Errorf("读取查询行失败: %w", err)
			}
			row := make(map[string]any, len(names))
			for i, name := range names {
				row[name] = normalizeQueryValue(values[i])
			}
			result.Rows = append(result.Rows, row)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("读取查询结果失败: %w", err)
		}
		return nil
	})
	if err != nil {
		return QueryResult{}, err
	}
	if len(result.Rows) > s.maxRows {
		result.Rows = result.Rows[:s.maxRows]
		result.Truncated = true
	}
	return result, nil
}

func (s *Service) findModel(id uint) (DataMount, error) {
	if id == 0 {
		return DataMount{}, ErrNotFound
	}
	var model DataMount
	if err := s.db.First(&model, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return DataMount{}, ErrNotFound
		}
		return DataMount{}, fmt.Errorf("读取数据挂载失败: %w", err)
	}
	return model, nil
}

func (m DataMount) view() (View, error) {
	var params map[string]any
	if err := json.Unmarshal([]byte(m.Params), &params); err != nil {
		return View{}, fmt.Errorf("解析挂载参数失败: %w", err)
	}
	if params == nil {
		params = make(map[string]any)
	}
	config := json.RawMessage(m.Config)
	if !json.Valid(config) {
		return View{}, errors.New("挂载配置不是有效 JSON")
	}
	return View{
		ID:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		Engine:      m.Engine,
		SQL:         m.SQL,
		Params:      params,
		Config:      config,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}, nil
}

func isUniqueConstraint(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var coded interface{ Code() int }
	if errors.As(err, &coded) && coded.Code() == 2067 {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}

func normalizeQueryValue(value any) any {
	if bytes, ok := value.([]byte); ok {
		return string(bytes)
	}
	return value
}

func resultColumnType(databaseType string) string {
	switch strings.ToLower(databaseType) {
	case "integer", "int", "bigint", "smallint", "tinyint":
		return "number"
	case "real", "double", "float", "numeric", "decimal":
		return "number"
	case "bool", "boolean":
		return "boolean"
	case "date", "datetime", "timestamp":
		return "datetime"
	default:
		return "text"
	}
}
