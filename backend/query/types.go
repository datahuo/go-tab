// Package query 提供绑定数据源的持久化只读查询。
package query

import (
	"encoding/json"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/goccy/go-yaml"
)

type Parameter struct {
	Type       string `json:"type" yaml:"type"`
	Required   bool   `json:"required" yaml:"required"`
	HasDefault bool   `json:"-" yaml:"-"`
	Default    any    `json:"default,omitempty" yaml:"default,omitempty"`
}

func (p *Parameter) UnmarshalJSON(data []byte) error {
	type plain Parameter
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*p = Parameter(value)
	_, p.HasDefault = fields["default"]
	return nil
}

func (p *Parameter) UnmarshalYAML(data []byte) error {
	type plain Parameter
	var value plain
	if err := yaml.Unmarshal(data, &value); err != nil {
		return err
	}
	var fields map[string]any
	if err := yaml.Unmarshal(data, &fields); err != nil {
		return err
	}
	*p = Parameter(value)
	_, p.HasDefault = fields["default"]
	return nil
}

type Definition struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	Name         string    `gorm:"column:name;size:120;not null;uniqueIndex:idx_query_definitions_name" json:"name"`
	Description  string    `gorm:"column:description;type:text" json:"description"`
	DataSourceID uint      `gorm:"column:data_source_id;not null;index:idx_query_definitions_source" json:"data_source_id"`
	SQL          string    `gorm:"column:sql;type:text;not null" json:"sql"`
	ParamSchema  string    `gorm:"column:param_schema;type:text;not null;default:'{}'" json:"-"`
	Enabled      bool      `gorm:"column:enabled;not null;default:true" json:"enabled"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (Definition) TableName() string { return "query_definitions" }

type WriteRequest struct {
	Name         string               `json:"name"`
	Description  string               `json:"description"`
	DataSourceID uint                 `json:"data_source_id"`
	SQL          string               `json:"sql"`
	ParamSchema  map[string]Parameter `json:"param_schema"`
	Enabled      *bool                `json:"enabled"`
}

type View struct {
	ID           uint                 `json:"id"`
	Name         string               `json:"name"`
	Description  string               `json:"description"`
	DataSourceID uint                 `json:"data_source_id"`
	SQL          string               `json:"sql"`
	ParamSchema  map[string]Parameter `json:"param_schema"`
	Enabled      bool                 `json:"enabled"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
}

type ExecuteRequest struct {
	Params map[string]any `json:"params"`
}

type Column struct {
	Field string `json:"field"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

type Result struct {
	Columns   []Column         `json:"columns"`
	Rows      []map[string]any `json:"rows"`
	Truncated bool             `json:"truncated"`
}

func (m Definition) view() (View, error) {
	var schema map[string]Parameter
	if err := json.Unmarshal([]byte(m.ParamSchema), &schema); err != nil {
		return View{}, err
	}
	if schema == nil {
		schema = map[string]Parameter{}
	}
	return View{ID: m.ID, Name: m.Name, Description: m.Description, DataSourceID: m.DataSourceID,
		SQL: m.SQL, ParamSchema: schema, Enabled: m.Enabled, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt}, nil
}

func SchemaSet() database.Set {
	models := []interface{}{&Definition{}}
	return database.Set{
		Namespace: database.Core,
		Version:   3,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "prepare query schema"},
			{Version: 2, Name: "prepare query schema"},
			{Version: 3, Name: "create query definitions", Models: models},
		},
	}
}
