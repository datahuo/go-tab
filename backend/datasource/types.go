package datasource

import (
	"time"

	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

// DataSource 是服务端持久化的数据源定义。DSN 只用于服务端连接，不进入任何 API 输出。
type DataSource struct {
	ID          uint      `gorm:"column:id;primaryKey" json:"id"`
	Name        string    `gorm:"column:name;size:120;not null;uniqueIndex:idx_data_sources_name" json:"name"`
	Description string    `gorm:"column:description;type:text" json:"description"`
	Driver      string    `gorm:"column:driver;size:32;not null;index:idx_data_sources_driver" json:"driver"`
	DSN         string    `gorm:"column:dsn;type:text;not null" json:"-"`
	Enabled     bool      `gorm:"column:enabled;not null" json:"enabled"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (DataSource) TableName() string { return "data_sources" }

// WriteRequest 是创建和更新共用的输入契约。更新时 DSN 留空表示保持不变。
type WriteRequest struct {
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	Driver      string                     `json:"driver"`
	DSN         string                     `json:"dsn"`
	Connection  *drivercontract.Connection `json:"connection,omitempty"`
	Enabled     *bool                      `json:"enabled"`
}

// View 是 API 输出契约，不包含 DSN 或其他连接凭据。
type View struct {
	ID          uint      `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Driver      string    `json:"driver"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TestResult struct {
	Status    string `json:"status"`
	Driver    string `json:"driver"`
	LatencyMS int64  `json:"latency_ms"`
}

func (m DataSource) view() View {
	return View{
		ID:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		Driver:      m.Driver,
		Enabled:     m.Enabled,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}
