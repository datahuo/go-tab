package pro

import (
	"encoding/json"
	"time"

	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"gorm.io/gorm"
)

const (
	FeatureSavedViews = "pro.saved_views"
	FeatureBoards     = "pro.boards"
	PermissionRead    = "pro.saved_views.read"
	PermissionWrite   = "pro.saved_views.write"
	PermissionBoard   = "pro.board.read"
)

// PermissionCatalog 是 pro 保存视图切片的权限目录。
var PermissionCatalog = []auth.Permission{
	{Code: PermissionRead, Name: "查看专业版保存视图", Description: "读取 pro 保存视图"},
	{Code: PermissionWrite, Name: "管理专业版保存视图", Description: "创建和删除 pro 保存视图"},
	{Code: PermissionBoard, Name: "查看专业版看板", Description: "读取 pro 私有内容包"},
}

// SavedView 是专业版保存视图；使用独立 pro 表，不修改开源 core schema。
type SavedView struct {
	ID          uint            `gorm:"column:id;primaryKey" json:"id"`
	Name        string          `gorm:"column:name;size:120;not null;uniqueIndex:idx_pro_saved_views_name" json:"name"`
	Description string          `gorm:"column:description;type:text" json:"description"`
	BoardID     string          `gorm:"column:board_id;size:64;not null" json:"board_id"`
	Config      json.RawMessage `gorm:"column:config;type:text;not null" json:"config"`
	CreatedAt   time.Time       `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt   time.Time       `gorm:"column:updated_at;not null" json:"updated_at"`
}

func (SavedView) TableName() string { return "pro_saved_views" }

// SchemaSet 返回独立 pro v1 迁移；Finalize 只补权限目录和内置管理员授权。
func SchemaSet() database.Set {
	return database.Set{
		Namespace: database.Pro,
		Version:   1,
		Models:    []interface{}{&SavedView{}},
		Steps: []database.MigrationStep{
			{Version: 1, Name: "create pro saved views", Models: []interface{}{&SavedView{}}},
		},
		Finalize: func(tx *gorm.DB) error { return auth.SyncAdminPermissions(tx, PermissionCatalog...) },
	}
}
