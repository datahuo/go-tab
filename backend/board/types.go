// Package board 提供看板 manifest、组件绑定与只读执行契约。
package board

import (
	"github.com/go-tab/go-tab/backend/query"
)

type WidgetType string

const (
	WidgetMetric WidgetType = "metric"
	WidgetTable  WidgetType = "table"
)

type Binding struct {
	QueryKey string         `json:"query_key" yaml:"query_key"`
	Params   map[string]any `json:"params" yaml:"params"`
}

type Widget struct {
	ID          string     `json:"id" yaml:"id"`
	Type        WidgetType `json:"type" yaml:"type"`
	Title       string     `json:"title" yaml:"title"`
	Description string     `json:"description" yaml:"description"`
	Format      string     `json:"format" yaml:"format"`
	Order       int        `json:"order" yaml:"order"`
	Binding     Binding    `json:"binding" yaml:"binding"`
}

type Manifest struct {
	ID                 string   `json:"id" yaml:"id"`
	Version            int      `json:"version" yaml:"version"`
	Name               string   `json:"name" yaml:"name"`
	Description        string   `json:"description" yaml:"description"`
	Order              int      `json:"order" yaml:"order"`
	RequiredPermission string   `json:"required_permission" yaml:"required_permission"`
	Widgets            []Widget `json:"widgets" yaml:"widgets"`
}

type SeedDataSource struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
}

type SeedQuery struct {
	Key         string                     `json:"key" yaml:"key"`
	Name        string                     `json:"name" yaml:"name"`
	Description string                     `json:"description" yaml:"description"`
	SQL         string                     `json:"sql" yaml:"sql"`
	ParamSchema map[string]query.Parameter `json:"param_schema" yaml:"param_schema"`
}

type Package struct {
	Manifest   Manifest       `json:"manifest" yaml:"manifest"`
	DataSource SeedDataSource `json:"data_source" yaml:"data_source"`
	Queries    []SeedQuery    `json:"queries" yaml:"queries"`
}

type ResolvedWidget struct {
	BoardID  string
	Widget   Widget
	QueryID  uint
	QueryKey string
	Params   map[string]any
}
