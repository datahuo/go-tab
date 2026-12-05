// Package auth 提供本地用户、会话与基于权限码的访问控制。
package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type User struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	Username     string    `gorm:"column:username;size:80;not null;uniqueIndex:idx_users_username" json:"username"`
	DisplayName  string    `gorm:"column:display_name;size:120;not null" json:"display_name"`
	PasswordHash string    `gorm:"column:password_hash;type:text;not null" json:"-"`
	Enabled      bool      `gorm:"column:enabled;not null;default:true" json:"enabled"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (User) TableName() string { return "users" }

type Role struct {
	ID          uint             `gorm:"column:id;primaryKey" json:"id"`
	Code        string           `gorm:"column:code;size:80;not null;uniqueIndex:idx_roles_code" json:"code"`
	Name        string           `gorm:"column:name;size:120;not null" json:"name"`
	Description string           `gorm:"column:description;type:text" json:"description"`
	Permissions []RolePermission `gorm:"-" json:"permissions"`
	CreatedAt   time.Time        `gorm:"column:created_at" json:"created_at"`
	UpdatedAt   time.Time        `gorm:"column:updated_at" json:"updated_at"`
}

func (Role) TableName() string { return "roles" }

type Permission struct {
	ID          uint   `gorm:"column:id;primaryKey" json:"id"`
	Code        string `gorm:"column:code;size:120;not null;uniqueIndex:idx_permissions_code" json:"code"`
	Name        string `gorm:"column:name;size:120;not null" json:"name"`
	Description string `gorm:"column:description;type:text" json:"description"`
}

func (Permission) TableName() string { return "permissions" }

type UserRole struct {
	UserID uint `gorm:"column:user_id;primaryKey" json:"user_id"`
	RoleID uint `gorm:"column:role_id;primaryKey;index:idx_user_roles_role" json:"role_id"`
}

func (UserRole) TableName() string { return "user_roles" }

// RolePermission 的 ResourceType/ResourceID 为空时表示域级权限；设置后仅授权指定资源。
type RolePermission struct {
	RoleID       uint   `gorm:"column:role_id;primaryKey" json:"role_id"`
	PermissionID uint   `gorm:"column:permission_id;primaryKey" json:"permission_id"`
	ResourceType string `gorm:"column:resource_type;size:32;not null;default:''" json:"resource_type"`
	ResourceID   uint   `gorm:"column:resource_id;not null;default:0" json:"resource_id"`
}

func (RolePermission) TableName() string { return "role_permissions" }

type Session struct {
	ID        uint       `gorm:"column:id;primaryKey" json:"-"`
	UserID    uint       `gorm:"column:user_id;not null;index:idx_sessions_user" json:"-"`
	TokenHash string     `gorm:"column:token_hash;size:64;not null;uniqueIndex:idx_sessions_token" json:"-"`
	ExpiresAt int64      `gorm:"column:expires_at;not null;index:idx_sessions_expiry" json:"-"`
	RevokedAt *time.Time `gorm:"column:revoked_at" json:"-"`
	CreatedAt time.Time  `gorm:"column:created_at" json:"-"`
}

func (Session) TableName() string { return "sessions" }

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

var PermissionCatalog = []Permission{
	{Code: "workspace.read", Name: "访问个人工作台"},
	{Code: "catalog.read", Name: "读取数据目录"},
	{Code: "datasource.read", Name: "读取数据源"},
	{Code: "datasource.write", Name: "管理数据源"},
	{Code: "query.read", Name: "读取查询"},
	{Code: "query.write", Name: "管理查询"},
	{Code: "query.execute", Name: "执行查询"},
	{Code: "board.read", Name: "读取看板"},
	{Code: "mount.read", Name: "读取数据挂载"},
	{Code: "mount.write", Name: "管理数据挂载"},
	{Code: "mount.execute", Name: "预览数据挂载"},
	{Code: "auth.manage", Name: "管理用户与角色"},
	{Code: "ops.manage", Name: "管理发布与审计"},
}
