package devtools

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Service 提供只读诊断能力：运行时环境信息与元数据库 Schema 探查。
type Service struct {
	db            *gorm.DB
	dbTarget      string
	version       string
	schemaVersion int
	startedAt     time.Time
	now           func() time.Time
}

// Options 控制 Service 的只读诊断输入。
type Options struct {
	// DBTarget 是脱敏后的数据库位置标识，仅用于展示，不回显凭据。
	DBTarget string
	// Version 是构建期注入的产品版本号。
	Version string
	// SchemaVersion 是当前 core schema 版本。
	SchemaVersion int
	// StartedAt 是服务启动时间；为空时使用创建 Service 的时间。
	StartedAt time.Time
}

// NewService 创建只读诊断服务；db 为 nil 时拒绝。
func NewService(db *gorm.DB, options Options) (*Service, error) {
	if db == nil {
		return nil, errors.New("诊断服务数据库未初始化")
	}
	if options.SchemaVersion <= 0 {
		return nil, errors.New("诊断服务 schema 版本无效")
	}
	started := options.StartedAt
	if started.IsZero() {
		started = time.Now().UTC()
	}
	return &Service{
		db:            db,
		dbTarget:      strings.TrimSpace(options.DBTarget),
		version:       strings.TrimSpace(options.Version),
		schemaVersion: options.SchemaVersion,
		startedAt:     started,
		now:           func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Service) silent() *gorm.DB {
	return s.db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

// Runtime 返回进程与数据库的运行时诊断信息；不含凭据或 DSN。
func (s *Service) Runtime() RuntimeInfo {
	return RuntimeInfo{
		Version:        s.version,
		GoVersion:      runtime.Version(),
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		PID:            os.Getpid(),
		StartedAt:      s.startedAt,
		UptimeSeconds:  int64(s.now().Sub(s.startedAt).Seconds()),
		DatabaseDriver: "sqlite",
		DatabaseTarget: s.dbTarget,
		SchemaVersion:  s.schemaVersion,
	}
}

// Tables 返回元数据库中全部表与视图的清单及估算行数；仅读取 sqlite_master 与 COUNT(*)，不触碰业务数据。
func (s *Service) Tables() ([]TableInfo, error) {
	type row struct {
		Name string `gorm:"column:name"`
		Type string `gorm:"column:type"`
	}
	var rows []row
	if err := s.silent().Raw(
		"SELECT name, type FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY type, name",
	).Scan(&rows).Error; err != nil {
		return nil, errors.New("读取元数据库表清单失败")
	}
	items := make([]TableInfo, 0, len(rows))
	for _, item := range rows {
		items = append(items, TableInfo{Name: item.Name, Type: item.Type, Rows: s.estimateRows(item.Name)})
	}
	return items, nil
}

// estimateRows 返回表的估算行数；失败时返回 0，不阻断清单返回。
func (s *Service) estimateRows(table string) int64 {
	var count int64
	if err := s.silent().Table(table).Count(&count).Error; err != nil {
		return 0
	}
	return count
}

// Columns 返回指定表的列清单；表名必须只包含字母、数字和下划线，防止注入。
func (s *Service) Columns(table string) ([]ColumnInfo, error) {
	table = strings.TrimSpace(table)
	if table == "" || !isSafeIdentifier(table) {
		return nil, ErrInvalidTable
	}
	rows, err := s.silent().Raw("PRAGMA table_info(" + table + ")").Rows()
	if err != nil {
		return nil, errors.New("读取元数据库列清单失败")
	}
	defer func() { _ = rows.Close() }()
	items := make([]ColumnInfo, 0)
	for rows.Next() {
		var cid, notNull, primaryKey int64
		var name, colType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, errors.New("读取元数据库列清单失败")
		}
		value := ""
		if defaultValue != nil {
			value = strings.TrimSpace(toString(defaultValue))
		}
		items = append(items, ColumnInfo{
			Name:         name,
			Type:         colType,
			Nullable:     notNull == 0 && primaryKey == 0,
			DefaultValue: value,
			PrimaryKey:   int(primaryKey),
			Comment:      "",
		})
	}
	if len(items) == 0 {
		return nil, ErrTableNotFound
	}
	return items, nil
}

// isSafeIdentifier 校验标识符仅包含字母、数字和下划线，且不以数字开头。
func isSafeIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		if r >= '0' && r <= '9' {
			if i == 0 {
				return false
			}
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' {
			continue
		}
		return false
	}
	return true
}

func toString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}
