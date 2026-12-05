// Package devtools 提供只读诊断接口：运行时环境与元数据库 Schema 查看。
// 本模块不新增 core 表，不提供任何写操作；一切结构变更仍走显式 CLI 迁移。
package devtools

import "time"

// RuntimeInfo 汇总进程与数据库的运行时诊断信息；不含任何凭据或 DSN。
type RuntimeInfo struct {
	// Version 是构建期注入的产品版本号。
	Version string `json:"version"`
	// GoVersion 是运行进程的 Go 工具链版本。
	GoVersion string `json:"go_version"`
	// OS 是运行进程的操作系统。
	OS string `json:"os"`
	// Arch 是运行进程的 CPU 架构。
	Arch string `json:"arch"`
	// PID 是服务进程 ID。
	PID int `json:"pid"`
	// StartedAt 是服务启动时间（UTC）。
	StartedAt time.Time `json:"started_at"`
	// UptimeSeconds 是服务已运行秒数。
	UptimeSeconds int64 `json:"uptime_seconds"`
	// DatabaseDriver 是元数据库驱动名（当前仅 sqlite）。
	DatabaseDriver string `json:"database_driver"`
	// DatabaseTarget 是脱敏后的数据库位置：SQLite 返回文件路径，不返回密码或 DSN。
	DatabaseTarget string `json:"database_target"`
	// SchemaVersion 是当前 core schema 版本。
	SchemaVersion int `json:"schema_version"`
}

// TableInfo 描述元数据库中的一张表或视图。
type TableInfo struct {
	// Name 是表名。
	Name string `json:"name"`
	// Type 为 table 或 view。
	Type string `json:"type"`
	// Rows 是估算行数；对大表不保证精确。
	Rows int64 `json:"rows"`
}

// ColumnInfo 描述表的一列。
type ColumnInfo struct {
	// Name 是列名。
	Name string `json:"name"`
	// Type 是列的声明类型。
	Type string `json:"type"`
	// Nullable 表示列是否允许 NULL。
	Nullable bool `json:"nullable"`
	// DefaultValue 是列的默认值表达式；无默认值时为空串。
	DefaultValue string `json:"default_value"`
	// PrimaryKey 是该列在主键中的序号，0 表示非主键列。
	PrimaryKey int `json:"primary_key"`
	// Comment 是列注释；SQLite 无列注释时为空串。
	Comment string `json:"comment"`
}
