package mount

import (
	"encoding/json"
	"time"
)

// DataMount 是产品内的数据挂载定义。SQL 与参数只保存在当前产品数据库，不进入公开核心示例。
type DataMount struct {
	ID          uint      `gorm:"column:id;primaryKey" json:"id"`
	Name        string    `gorm:"column:name;size:120;not null;uniqueIndex:idx_data_mounts_name" json:"name"`
	Description string    `gorm:"column:description;type:text" json:"description"`
	Engine      string    `gorm:"column:engine;size:32;not null;index:idx_data_mounts_engine" json:"engine"`
	SQL         string    `gorm:"column:sql;type:text;not null" json:"sql"`
	Params      string    `gorm:"column:params;type:text;not null;default:'{}'" json:"-"`
	Config      string    `gorm:"column:config;type:text;not null;default:'{}'" json:"-"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (DataMount) TableName() string { return "data_mounts" }

// WriteRequest 是创建和更新共用的输入契约。Config 在服务层按 Engine 严格解析。
type WriteRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Engine      string          `json:"engine"`
	SQL         string          `json:"sql"`
	Params      map[string]any  `json:"params"`
	Config      json.RawMessage `json:"config"`
}

// View 是 API 输出契约，避免把数据库内的 JSON 字符串暴露给前端。
type View struct {
	ID          uint            `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Engine      string          `json:"engine"`
	SQL         string          `json:"sql"`
	Params      map[string]any  `json:"params"`
	Config      json.RawMessage `json:"config"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// QueryRequest 允许预览时临时覆盖参数，不修改已保存的挂载定义。
type QueryRequest struct {
	Params map[string]any `json:"params"`
}

// QueryResult 是统一查询结果，与表格引擎解耦。
type QueryResult struct {
	Columns   []ResultColumn   `json:"columns"`
	Rows      []map[string]any `json:"rows"`
	Truncated bool             `json:"truncated"`
}

// ResultColumn 只描述查询结果，不包含任何引擎特有配置。
type ResultColumn struct {
	Field string `json:"field"`
	Title string `json:"title"`
	Type  string `json:"type"`
}
