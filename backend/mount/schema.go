package mount

import "github.com/go-tab/go-tab/backend/database"

// SchemaSet 描述数据挂载在 core 命名空间中的迁移目标。
func SchemaSet() database.Set {
	models := []interface{}{&DataMount{}}
	return database.Set{
		Namespace: database.Core,
		Version:   1,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "create data mounts", Models: models},
		},
	}
}
