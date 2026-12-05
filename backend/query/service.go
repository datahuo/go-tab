package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/mount"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	ErrNotFound         = errors.New("查询定义不存在")
	ErrConflict         = errors.New("查询名称已存在")
	ErrSourceInUse      = errors.New("数据源仍被查询定义使用")
	ErrConnectionFailed = errors.New("查询数据源连接失败")
)

type ServiceOptions struct {
	DriverRegistry *datasource.DriverRegistry
	MaxRows        int
	Timeout        time.Duration
}

type Service struct {
	db       *gorm.DB
	registry *datasource.DriverRegistry
	maxRows  int
	timeout  time.Duration
}

func NewService(db *gorm.DB, options ServiceOptions) (*Service, error) {
	if db == nil || options.DriverRegistry == nil {
		return nil, errors.New("查询数据库或驱动注册表未初始化")
	}
	if options.MaxRows == 0 {
		options.MaxRows = 1000
	}
	if options.MaxRows < 1 || options.MaxRows > 10000 {
		return nil, errors.New("查询最大行数必须在 1–10000 之间")
	}
	if options.Timeout == 0 {
		options.Timeout = 5 * time.Second
	}
	if options.Timeout <= 0 {
		return nil, errors.New("查询超时时间必须大于 0")
	}
	return &Service{db: db, registry: options.DriverRegistry, maxRows: options.MaxRows, timeout: options.Timeout}, nil
}

func (s *Service) silent() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func (s *Service) validateSource(id uint) error {
	var count int64
	if err := s.silent().Model(&datasource.DataSource{}).Where("id = ? AND enabled = ?", id, true).Count(&count).Error; err != nil {
		return errors.New("读取数据源失败")
	}
	if count == 0 {
		return invalid("数据源不存在或已停用")
	}
	return nil
}

func (s *Service) Create(request WriteRequest) (View, error) {
	normalized, err := NormalizeWrite(request)
	if err != nil {
		return View{}, err
	}
	if err := s.validateSource(normalized.DataSourceID); err != nil {
		return View{}, err
	}
	schema, err := MarshalParameterSchema(normalized.ParamSchema)
	if err != nil {
		return View{}, err
	}
	enabled := normalized.Enabled == nil || *normalized.Enabled
	model := Definition{Name: normalized.Name, Description: normalized.Description, DataSourceID: normalized.DataSourceID,
		SQL: normalized.SQL, ParamSchema: schema, Enabled: enabled}
	if err := s.silent().Create(&model).Error; err != nil {
		if unique(err) {
			return View{}, ErrConflict
		}
		return View{}, errors.New("创建查询定义失败")
	}
	return model.view()
}

func (s *Service) Update(id uint, request WriteRequest) (View, error) {
	if _, err := s.find(id); err != nil {
		return View{}, err
	}
	normalized, err := NormalizeWrite(request)
	if err != nil {
		return View{}, err
	}
	if err := s.validateSource(normalized.DataSourceID); err != nil {
		return View{}, err
	}
	schema, err := MarshalParameterSchema(normalized.ParamSchema)
	if err != nil {
		return View{}, err
	}
	enabled := normalized.Enabled == nil || *normalized.Enabled
	result := s.silent().Model(&Definition{}).Where("id = ?", id).Updates(map[string]any{
		"name": normalized.Name, "description": normalized.Description, "data_source_id": normalized.DataSourceID,
		"sql": normalized.SQL, "param_schema": schema, "enabled": enabled,
	})
	if result.Error != nil {
		if unique(result.Error) {
			return View{}, ErrConflict
		}
		return View{}, errors.New("更新查询定义失败")
	}
	return s.Get(id)
}

func (s *Service) Get(id uint) (View, error) {
	model, err := s.find(id)
	if err != nil {
		return View{}, err
	}
	return model.view()
}

func (s *Service) GetByName(name string) (View, error) {
	var model Definition
	if err := s.silent().Where("name = ?", name).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return View{}, ErrNotFound
		}
		return View{}, errors.New("读取查询定义失败")
	}
	return model.view()
}

func (s *Service) List() ([]View, error) {
	var models []Definition
	if err := s.silent().Order("updated_at DESC, id DESC").Find(&models).Error; err != nil {
		return nil, errors.New("读取查询列表失败")
	}
	views := make([]View, 0, len(models))
	for _, model := range models {
		view, err := model.view()
		if err != nil {
			return nil, errors.New("查询参数 schema 损坏")
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *Service) Delete(id uint) error {
	if id == 0 {
		return ErrNotFound
	}
	result := s.silent().Delete(&Definition{}, id)
	if result.Error != nil {
		return errors.New("删除查询定义失败")
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) SourceUsage(id uint) (int64, error) {
	var count int64
	err := s.silent().Model(&Definition{}).Where("data_source_id = ?", id).Count(&count).Error
	return count, err
}

func (s *Service) Execute(ctx context.Context, id uint, overrides map[string]any) (Result, error) {
	model, err := s.find(id)
	if err != nil {
		return Result{}, err
	}
	if !model.Enabled {
		return Result{}, invalid("查询定义已停用")
	}
	params, err := resolveParams(model.ParamSchema, overrides)
	if err != nil {
		return Result{}, err
	}
	bound, args, err := mount.BindNamedParams(model.SQL, params)
	if err != nil {
		return Result{}, err
	}
	var source datasource.DataSource
	if err := s.silent().First(&source, model.DataSourceID).Error; err != nil {
		return Result{}, invalid("查询数据源不存在")
	}
	if !source.Enabled {
		return Result{}, invalid("查询数据源已停用")
	}
	return s.executeBound(ctx, source, bound, args)
}

// ExecuteTemporary 执行工作台临时 SQL，复用持久化查询的校验、只读会话与结果上限。
func (s *Service) ExecuteTemporary(ctx context.Context, sourceID uint, sqlText string, params map[string]any) (Result, error) {
	if sourceID == 0 {
		return Result{}, invalid("必须选择数据源")
	}
	sqlText, err := mount.NormalizeSQL(sqlText)
	if err != nil {
		return Result{}, invalid("%v", err)
	}
	if len(sqlText) > 200000 {
		return Result{}, invalid("SQL 文本不能超过 200000 个字符")
	}
	for name, value := range params {
		if !mount.ValidParamName(name) {
			return Result{}, invalid("参数名 %q 无效", name)
		}
		if value != nil {
			switch value.(type) {
			case string, bool, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
			default:
				return Result{}, invalid("查询参数 %q 必须是标量或 null", name)
			}
		}
	}
	bound, args, err := mount.BindNamedParams(sqlText, params)
	if err != nil {
		return Result{}, invalid("%v", err)
	}
	var source datasource.DataSource
	if err := s.silent().First(&source, sourceID).Error; err != nil {
		return Result{}, invalid("查询数据源不存在")
	}
	if !source.Enabled {
		return Result{}, invalid("查询数据源已停用")
	}
	return s.executeBound(ctx, source, bound, args)
}

func (s *Service) executeBound(ctx context.Context, source datasource.DataSource, bound string, args []any) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	session, err := s.registry.OpenReadOnly(ctx, source.Driver, source.DSN)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, invalid("查询执行超时")
		}
		var validation *datasource.ValidationError
		if errors.As(err, &validation) {
			return Result{}, invalid("%s", validation.Error())
		}
		return Result{}, ErrConnectionFailed
	}
	defer func() { _ = session.Close() }()
	wrapped := "SELECT __go_tab_result.* FROM (\n" + bound + "\n) AS __go_tab_result LIMIT " + fmt.Sprint(s.maxRows+1)
	rows, err := session.QueryContext(ctx, wrapped, args...)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, invalid("查询执行超时")
		}
		// 返回详细错误以便调试
		return Result{}, invalid("执行只读查询失败：%v", err)
	}
	defer rows.Close()
	return readRows(rows, s.maxRows)
}

func resolveParams(raw string, overrides map[string]any) (map[string]any, error) {
	var schema map[string]Parameter
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		return nil, errors.New("查询参数 schema 损坏")
	}
	for name := range overrides {
		if _, ok := schema[name]; !ok {
			return nil, invalid("查询参数未声明：%s", name)
		}
	}
	params := make(map[string]any, len(schema))
	for name, parameter := range schema {
		value, exists := overrides[name]
		if !exists {
			if parameter.HasDefault {
				value, exists = parameter.Default, true
			}
		}
		if !exists {
			if parameter.Required {
				return nil, invalid("查询参数缺失：%s", name)
			}
			value = nil
		}
		if !validParameterType(parameter.Type, value) {
			return nil, invalid("查询参数 %q 的类型应为 %s", name, parameter.Type)
		}
		params[name] = mount.NormalizeQueryValue(value)
	}
	return params, nil
}

func (s *Service) find(id uint) (Definition, error) {
	if id == 0 {
		return Definition{}, ErrNotFound
	}
	var model Definition
	if err := s.silent().First(&model, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Definition{}, ErrNotFound
		}
		return Definition{}, errors.New("读取查询定义失败")
	}
	return model, nil
}

func readRows(rows *sql.Rows, maxRows int) (Result, error) {
	names, err := rows.Columns()
	if err != nil {
		return Result{}, invalid("读取查询列失败")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return Result{}, invalid("读取查询列类型失败")
	}
	result := Result{Columns: make([]Column, 0, len(names)), Rows: make([]map[string]any, 0)}
	seen := make(map[string]bool, len(names))
	for i, name := range names {
		if seen[name] || renamedDuplicate(name, names, seen) {
			return Result{}, invalid("查询结果包含重复列名：%s", name)
		}
		seen[name] = true
		kind := "text"
		if i < len(types) {
			kind = mount.ResultColumnType(types[i].DatabaseTypeName())
		}
		result.Columns = append(result.Columns, Column{Field: name, Title: name, Type: kind})
	}
	for rows.Next() {
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return Result{}, invalid("读取查询行失败")
		}
		row := make(map[string]any, len(names))
		for i, name := range names {
			row[name] = mount.NormalizeQueryValue(values[i])
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "interrupted") {
			return Result{}, invalid("查询执行超时")
		}
		return Result{}, invalid("读取查询结果失败")
	}
	if len(result.Rows) > maxRows {
		result.Rows = result.Rows[:maxRows]
		result.Truncated = true
	}
	return result, nil
}

// SQLite 会给重复结果列自动追加 :1、:2；包装子查询后仍需拒绝这种歧义契约。
func renamedDuplicate(name string, names []string, seen map[string]bool) bool {
	base, suffix, ok := strings.Cut(name, ":")
	if !ok || base == "" || len(suffix) == 0 || suffix[0] == '0' {
		return false
	}
	for _, char := range suffix {
		if char < '0' || char > '9' {
			return false
		}
	}
	if seen[base] {
		return true
	}
	for i := 1; i < len(names); i++ {
		if names[i] != name && strings.HasPrefix(names[i], base+":") && seen[names[i]] {
			return true
		}
	}
	return false
}

func unique(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var coded interface{ Code() int }
	return errors.As(err, &coded) && coded.Code() == 2067 || strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}
