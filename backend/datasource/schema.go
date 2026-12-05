package datasource

import "github.com/go-tab/go-tab/backend/database"

// SchemaSet 定义数据源在 core 命名空间中的显式迁移契约。
func SchemaSet() database.Set {
	models := []interface{}{&DataSource{}}
	return database.Set{
		Namespace: database.Core,
		Version:   2,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "prepare data source schema"},
			{Version: 2, Name: "create data sources", Models: models},
		},
	}
}
