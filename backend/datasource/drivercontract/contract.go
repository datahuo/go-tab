// Package drivercontract 定义数据源驱动与数据源服务之间的最小契约。
package drivercontract

import (
	"context"
	"database/sql"
	"errors"
)

// Connection 是结构化连接输入；密码只用于服务端构造 DSN。
type Connection struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Database   string `json:"database"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	SQLitePath string `json:"sqlite_path"`
}

// ConnectionField 描述管理台结构化表单字段。
type ConnectionField struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Placeholder string `json:"placeholder,omitempty"`
}

// DriverInfo 是展示给管理端的驱动元数据。
type DriverInfo struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	SupportsCatalog bool              `json:"supports_catalog"`
	Fields          []ConnectionField `json:"connection_fields"`
}

// Driver 负责校验连接配置并创建只由当前请求持有的连接。
// 实现不得记录或返回包含凭据的 DSN。
type Driver interface {
	ID() string
	Info() DriverInfo
	ValidateDSN(dsn string) error
	Open(ctx context.Context, dsn string) (*sql.DB, error)
}

// Connector 是支持结构化连接表单的驱动能力。previousDSN 仅用于保留未重新填写的密码。
type Connector interface {
	BuildDSN(connection Connection, previousDSN string) (string, error)
}

// ReadOnlySession 是一次请求持有的只读会话。
type ReadOnlySession interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	Close() error
}

// CatalogObject 是表或视图的元数据摘要。
type CatalogObject struct {
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Comment string          `json:"comment"`
	Columns []CatalogColumn `json:"columns"`
	Indexes []CatalogIndex  `json:"indexes"`
}

// CatalogColumn 描述对象列；SQLite 没有原生列注释。
type CatalogColumn struct {
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Nullable   bool    `json:"nullable"`
	PrimaryKey bool    `json:"primary_key"`
	Comment    string  `json:"comment"`
	Default    *string `json:"default,omitempty"`
}

// CatalogIndex 描述对象索引及索引列顺序。
type CatalogIndex struct {
	Name    string   `json:"name"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

// CatalogSchema 是一个数据库 Schema 及其对象清单。
type CatalogSchema struct {
	Name    string          `json:"name"`
	Objects []CatalogObject `json:"objects"`
}

// Catalog 是单次请求读取的完整目录快照，不包含连接信息。
type Catalog struct {
	Schemas []CatalogSchema `json:"schemas"`
}

// ErrCatalogTooLarge 表示驱动主动拒绝返回超过安全上限的目录，不包含连接信息。
var ErrCatalogTooLarge = errors.New("目录结果超过驱动上限")

// CatalogDriver 是可选数据目录能力。实现必须只读、限制结果量并遵守调用方 context。
type CatalogDriver interface {
	ReadCatalog(ctx context.Context, dsn string) (Catalog, error)
}

// ReadOnlyDriver 是可选只读执行能力；未实现该接口的驱动必须拒绝执行。
type ReadOnlyDriver interface {
	OpenReadOnly(ctx context.Context, dsn string) (ReadOnlySession, error)
}
