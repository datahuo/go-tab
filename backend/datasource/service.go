package datasource

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	ErrNotFound         = errors.New("数据源不存在")
	ErrConflict         = errors.New("数据源名称已存在")
	ErrConnectionFailed = errors.New("数据源连接失败")
	ErrSourceInUse      = errors.New("数据源仍被查询定义使用")
)

type ServiceOptions struct {
	DriverRegistry *DriverRegistry
	SourceUsage    func(uint) (int64, error)
}

type Service struct {
	db          *gorm.DB
	registry    *DriverRegistry
	sourceUsage func(uint) (int64, error)
}

func NewService(db *gorm.DB, options ServiceOptions) (*Service, error) {
	if db == nil {
		return nil, errors.New("数据库未初始化")
	}
	if options.DriverRegistry == nil {
		return nil, errors.New("数据源驱动注册表未初始化")
	}
	return &Service{db: db, registry: options.DriverRegistry, sourceUsage: options.SourceUsage}, nil
}

func (s *Service) silentDB() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func (s *Service) Drivers() []DriverInfo { return s.registry.Drivers() }

// Source 仅向同进程的可信模块提供连接定义；HTTP handler 不得直接序列化该模型。
func (s *Service) Source(id uint) (DataSource, error) { return s.findModel(id) }

func (s *Service) Create(request WriteRequest) (View, error) {
	normalized, err := normalizeWrite(request, s.registry, nil)
	if err != nil {
		return View{}, err
	}
	model := DataSource{
		Name: normalized.Name, Description: normalized.Description, Driver: normalized.Driver,
		DSN: normalized.DSN, Enabled: normalized.Enabled,
	}
	if err := s.silentDB().Create(&model).Error; err != nil {
		if isUniqueConstraint(err) {
			return View{}, ErrConflict
		}
		return View{}, errors.New("创建数据源失败")
	}
	return model.view(), nil
}

func (s *Service) Update(id uint, request WriteRequest) (View, error) {
	existing, err := s.findModel(id)
	if err != nil {
		return View{}, err
	}
	normalized, err := normalizeWrite(request, s.registry, &existing)
	if err != nil {
		return View{}, err
	}
	dsn := normalized.DSN
	result := s.silentDB().Model(&DataSource{}).Where("id = ?", id).Updates(map[string]any{
		"name": normalized.Name, "description": normalized.Description, "driver": normalized.Driver,
		"dsn": dsn, "enabled": normalized.Enabled,
	})
	if result.Error != nil {
		if isUniqueConstraint(result.Error) {
			return View{}, ErrConflict
		}
		return View{}, errors.New("更新数据源失败")
	}
	if result.RowsAffected == 0 {
		return View{}, ErrNotFound
	}
	return s.Get(id)
}

func (s *Service) Get(id uint) (View, error) {
	model, err := s.findModel(id)
	if err != nil {
		return View{}, err
	}
	return model.view(), nil
}

func (s *Service) List(driver string) ([]View, error) {
	driver = strings.TrimSpace(driver)
	if driver != "" && !s.registry.Has(driver) {
		return nil, invalid("不支持的数据源驱动：%s", driver)
	}
	query := s.silentDB().Order("updated_at DESC, id DESC")
	if driver != "" {
		query = query.Where("driver = ?", driver)
	}
	var models []DataSource
	if err := query.Find(&models).Error; err != nil {
		return nil, errors.New("读取数据源列表失败")
	}
	views := make([]View, 0, len(models))
	for _, model := range models {
		views = append(views, model.view())
	}
	return views, nil
}

func (s *Service) Delete(id uint) error {
	if s.sourceUsage != nil {
		count, err := s.sourceUsage(id)
		if err != nil {
			return errors.New("检查数据源引用失败")
		}
		if count > 0 {
			return ErrSourceInUse
		}
	}
	result := s.silentDB().Delete(&DataSource{}, id)
	if result.Error != nil {
		return errors.New("删除数据源失败")
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) Test(ctx context.Context, id uint) (TestResult, error) {
	model, err := s.findModel(id)
	if err != nil {
		return TestResult{}, err
	}
	if !model.Enabled {
		return TestResult{}, invalid("数据源已停用")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	db, err := s.registry.Open(ctx, model.Driver, model.DSN)
	if err != nil {
		if errors.Is(err, ErrConnectionFailed) {
			return TestResult{}, ErrConnectionFailed
		}
		return TestResult{}, invalid("数据源连接配置无效")
	}
	defer func() { _ = db.Close() }()
	return TestResult{Status: "ok", Driver: model.Driver, LatencyMS: time.Since(started).Milliseconds()}, nil
}

func (s *Service) findModel(id uint) (DataSource, error) {
	if id == 0 {
		return DataSource{}, ErrNotFound
	}
	var model DataSource
	if err := s.silentDB().First(&model, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return DataSource{}, ErrNotFound
		}
		return DataSource{}, errors.New("读取数据源失败")
	}
	return model, nil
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
