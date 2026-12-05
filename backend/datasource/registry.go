// Package datasource 提供数据源定义、驱动注册和连接测试。
package datasource

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

// Driver 与 DriverInfo 从稳定契约包转出。
type Driver = drivercontract.Driver
type DriverInfo = drivercontract.DriverInfo
type Connection = drivercontract.Connection
type ReadOnlySession = drivercontract.ReadOnlySession
type Catalog = drivercontract.Catalog
type CatalogSchema = drivercontract.CatalogSchema
type CatalogObject = drivercontract.CatalogObject
type CatalogColumn = drivercontract.CatalogColumn
type CatalogIndex = drivercontract.CatalogIndex

// ErrCatalogTooLarge 从驱动契约转出，供目录服务映射为安全的用户错误。
var ErrCatalogTooLarge = drivercontract.ErrCatalogTooLarge

var driverIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// DriverRegistry 持有当前产品实际装配的数据源驱动。
type DriverRegistry struct {
	mu      sync.RWMutex
	drivers map[string]Driver
}

func NewDriverRegistry(drivers ...Driver) (*DriverRegistry, error) {
	registry := &DriverRegistry{drivers: make(map[string]Driver, len(drivers))}
	for _, driver := range drivers {
		if err := registry.Register(driver); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func (r *DriverRegistry) Register(driver Driver) error {
	if r == nil {
		return fmt.Errorf("驱动注册表未初始化")
	}
	if driver == nil {
		return fmt.Errorf("数据源驱动不能为 nil")
	}
	id := driver.ID()
	if !driverIDPattern.MatchString(id) {
		return fmt.Errorf("数据源驱动 ID %q 必须为 1–32 位小写字母、数字或连字符", id)
	}
	info := driver.Info()
	if info.ID != id {
		return fmt.Errorf("数据源驱动 %q 的元数据 ID 不一致：%q", id, info.ID)
	}
	if strings.TrimSpace(info.Name) == "" {
		return fmt.Errorf("数据源驱动 %q 缺少显示名称", id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.drivers == nil {
		r.drivers = make(map[string]Driver)
	}
	if _, exists := r.drivers[id]; exists {
		return fmt.Errorf("数据源驱动重复注册：%s", id)
	}
	r.drivers[id] = driver
	return nil
}

func (r *DriverRegistry) Drivers() []DriverInfo {
	if r == nil {
		return []DriverInfo{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]DriverInfo, 0, len(r.drivers))
	for id, driver := range r.drivers {
		info := driver.Info()
		info.ID = id
		items = append(items, info)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (r *DriverRegistry) Has(id string) bool {
	_, ok := r.driver(id)
	return ok
}

func (r *DriverRegistry) ValidateDSN(id, dsn string) error {
	driver, ok := r.driver(id)
	if !ok {
		return invalid("不支持的数据源驱动：%s", id)
	}
	if err := driver.ValidateDSN(dsn); err != nil {
		return invalid("%s 连接配置无效", driver.Info().Name)
	}
	return nil
}

func (r *DriverRegistry) BuildDSN(id string, connection Connection, previousDSN string) (string, error) {
	driver, ok := r.driver(id)
	if !ok {
		return "", invalid("不支持的数据源驱动：%s", id)
	}
	connector, ok := driver.(drivercontract.Connector)
	if !ok {
		return "", invalid("数据源驱动不支持结构化连接配置")
	}
	dsn, err := connector.BuildDSN(connection, previousDSN)
	if err != nil {
		return "", invalid("%s 连接配置无效", driver.Info().Name)
	}
	if err := driver.ValidateDSN(dsn); err != nil {
		return "", invalid("%s 连接配置无效", driver.Info().Name)
	}
	return dsn, nil
}

func (r *DriverRegistry) OpenReadOnly(ctx context.Context, id, dsn string) (ReadOnlySession, error) {
	driver, ok := r.driver(id)
	if !ok {
		return nil, invalid("不支持的数据源驱动：%s", id)
	}
	readOnly, ok := driver.(drivercontract.ReadOnlyDriver)
	if !ok {
		return nil, invalid("数据源驱动不支持安全只读执行")
	}
	session, err := readOnly.OpenReadOnly(ctx, dsn)
	if err != nil {
		return nil, ErrConnectionFailed
	}
	return session, nil
}

func (r *DriverRegistry) ReadCatalog(ctx context.Context, id, dsn string) (Catalog, error) {
	driver, ok := r.driver(id)
	if !ok {
		return Catalog{}, invalid("不支持的数据源驱动：%s", id)
	}
	catalogDriver, ok := driver.(drivercontract.CatalogDriver)
	if !ok {
		return Catalog{}, invalid("数据源驱动不支持数据目录")
	}
	catalog, err := catalogDriver.ReadCatalog(ctx, dsn)
	if err != nil {
		if ctx.Err() != nil {
			return Catalog{}, ctx.Err()
		}
		if errors.Is(err, ErrCatalogTooLarge) {
			return Catalog{}, ErrCatalogTooLarge
		}
		return Catalog{}, ErrConnectionFailed
	}
	return catalog, nil
}

func (r *DriverRegistry) Open(ctx context.Context, id, dsn string) (*sql.DB, error) {
	driver, ok := r.driver(id)
	if !ok {
		return nil, invalid("不支持的数据源驱动：%s", id)
	}
	db, err := driver.Open(ctx, dsn)
	if err != nil {
		return nil, ErrConnectionFailed
	}
	return db, nil
}

func (r *DriverRegistry) driver(id string) (Driver, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	driver, ok := r.drivers[id]
	return driver, ok
}
