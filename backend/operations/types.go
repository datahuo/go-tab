// Package operations 提供发布状态与关键操作审计，不依赖具体业务页面。
package operations

import "time"

const (
	ReleaseActive      = "active"
	ReleaseRolledBack  = "rolled_back"
	OperationSucceeded = "succeeded"
	OperationFailed    = "failed"
)

// Release 是一次可撤回的产品发布记录；同一时刻最多一个 active 发布。
type Release struct {
	ID           uint       `gorm:"column:id;primaryKey" json:"id"`
	Version      string     `gorm:"column:version;size:80;not null;uniqueIndex:idx_releases_version" json:"version"`
	Status       string     `gorm:"column:status;size:32;not null;index:idx_releases_status" json:"status"`
	Notes        string     `gorm:"column:notes;type:text" json:"notes"`
	CreatedBy    uint       `gorm:"column:created_by;not null" json:"created_by"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	RolledBackBy *uint      `gorm:"column:rolled_back_by" json:"rolled_back_by"`
	RolledBackAt *time.Time `gorm:"column:rolled_back_at" json:"rolled_back_at"`
}

func (Release) TableName() string { return "releases" }

// AuditEvent 只保存受控元数据，不保存请求体、请求头、SQL 或凭据。
type AuditEvent struct {
	ID           uint      `gorm:"column:id;primaryKey" json:"id"`
	RequestID    string    `gorm:"column:request_id;size:64;not null;index:idx_audit_events_request" json:"request_id"`
	ActorID      uint      `gorm:"column:actor_id;not null;default:0;index:idx_audit_events_actor" json:"actor_id"`
	ActorName    string    `gorm:"column:actor_name;size:80;not null;default:''" json:"actor_name"`
	Action       string    `gorm:"column:action;size:120;not null;index:idx_audit_events_action" json:"action"`
	ResourceType string    `gorm:"column:resource_type;size:32;not null;default:''" json:"resource_type"`
	ResourceID   uint      `gorm:"column:resource_id;not null;default:0" json:"resource_id"`
	Outcome      string    `gorm:"column:outcome;size:16;not null;index:idx_audit_events_outcome" json:"outcome"`
	StatusCode   int       `gorm:"column:status_code;not null" json:"status_code"`
	CreatedAt    time.Time `gorm:"column:created_at;index:idx_audit_events_created" json:"created_at"`
}

func (AuditEvent) TableName() string { return "audit_events" }

type ReleaseRequest struct {
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	RequestID string `json:"-"`
}
