// Package workspace 提供按用户隔离的个人工作台最近访问。
package workspace

import (
	"time"

	"github.com/go-tab/go-tab/backend/database"
)

// WorkspaceVisit 只保存导航元数据，不保存查询串、SQL、token 或业务数据。
type WorkspaceVisit struct {
	ID            uint      `gorm:"column:id;primaryKey" json:"id"`
	UserID        uint      `gorm:"column:user_id;not null;uniqueIndex:idx_workspace_visits_user_path,priority:1;index:idx_workspace_visits_user_time,priority:1" json:"user_id"`
	Path          string    `gorm:"column:path;size:512;not null;uniqueIndex:idx_workspace_visits_user_path,priority:2" json:"path"`
	Title         string    `gorm:"column:title;size:120;not null" json:"title"`
	LastVisitedAt time.Time `gorm:"column:last_visited_at;not null;index:idx_workspace_visits_user_time,priority:2" json:"last_visited_at"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (WorkspaceVisit) TableName() string { return "workspace_visits" }

type RecordRequest struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// SchemaSet 定义个人工作台最近访问的独立增量迁移。
func SchemaSet() database.Set {
	models := []interface{}{&WorkspaceVisit{}}
	return database.Set{
		Namespace: database.Core,
		Version:   6,
		Models:    models,
		Steps: []database.MigrationStep{
			{Version: 1, Name: "prepare workspace schema"},
			{Version: 2, Name: "prepare workspace schema"},
			{Version: 3, Name: "prepare workspace schema"},
			{Version: 4, Name: "prepare workspace schema"},
			{Version: 5, Name: "prepare workspace schema"},
			{Version: 6, Name: "create workspace visits", Models: models},
		},
	}
}
