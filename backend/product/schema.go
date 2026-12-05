// Package product 定义开源产品的核心 schema 组合。
package product

import (
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/operations"
	"github.com/go-tab/go-tab/backend/query"
	"github.com/go-tab/go-tab/backend/workspace"
	"gorm.io/gorm"
)

// SchemaSet 组合当前开源产品全部核心模型；启动只校验，不自动迁移。
func SchemaSet() database.Set {
	mountModels := mount.SchemaSet().Models
	datasourceModels := []interface{}{&datasource.DataSource{}}
	queryModels := []interface{}{&query.Definition{}}
	authModels := auth.SchemaSet().Models
	operationsModels := operations.SchemaSet().Models
	workspaceModels := workspace.SchemaSet().Models
	workbenchModels := query.WorkbenchModels()
	models := append([]interface{}{}, mountModels...)
	models = append(models, datasourceModels...)
	models = append(models, queryModels...)
	models = append(models, authModels...)
	models = append(models, operationsModels...)
	models = append(models, workspaceModels...)
	models = append(models, workbenchModels...)
	return database.Set{
		Namespace: database.Core,
		Version:   7,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "create data mounts", Models: mountModels},
			{Version: 2, Name: "create data sources", Models: datasourceModels},
			{Version: 3, Name: "create query definitions", Models: queryModels},
			{Version: 4, Name: "create authentication tables", Models: authModels},
			{Version: 5, Name: "create releases and audit events", Models: operationsModels},
			{Version: 6, Name: "create workspace visits", Models: workspaceModels},
			{Version: 7, Name: "create query workbench tables", Models: workbenchModels},
		},
		Finalize: func(tx *gorm.DB) error { return auth.SyncAdminPermissions(tx) },
	}
}
