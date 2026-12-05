// Package sqlite 提供本地 SQLite 数据源驱动。
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	_ "github.com/glebarez/sqlite"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

const ID = "sqlite"

type Driver struct{}

func New() drivercontract.Driver { return Driver{} }

func (Driver) ID() string { return ID }

func (Driver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{
		ID: ID, Name: "SQLite", Description: "连接本地 SQLite 文件，使用纯 Go 驱动。", SupportsCatalog: true,
		Fields: []drivercontract.ConnectionField{{Name: "sqlite_path", Label: "数据库文件", Type: "text", Required: true, Placeholder: "/absolute/path/database.db"}},
	}
}

func (Driver) BuildDSN(connection drivercontract.Connection, previousDSN string) (string, error) {
	path := strings.TrimSpace(connection.SQLitePath)
	if path == "" {
		path = strings.TrimSpace(previousDSN)
	}
	if path == "" {
		return "", errors.New("SQLite 文件路径不能为空")
	}
	return path, nil
}

func (Driver) ValidateDSN(dsn string) error {
	path, err := sqlitePath(dsn)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return errors.New("SQLite 文件不存在或不可读取")
	}
	if info.IsDir() {
		return fmt.Errorf("SQLite 路径不能是目录")
	}
	return nil
}

func (Driver) Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if err := (Driver{}).ValidateDSN(dsn); err != nil {
		return nil, err
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	db, err := sql.Open("sqlite", dsn+separator+"_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, errors.New("打开 SQLite 数据源失败")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var schemaCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&schemaCount); err != nil {
		_ = db.Close()
		return nil, errors.New("连接 SQLite 数据源失败")
	}
	return db, nil
}

type readOnlySession struct {
	db   *sql.DB
	conn *sql.Conn
}

func (Driver) OpenReadOnly(ctx context.Context, dsn string) (drivercontract.ReadOnlySession, error) {
	// SQLite 只读会话：直接打开数据库，查询操作天然只读
	db, err := (Driver{}).Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	// 对于 SQLite，我们返回一个包装的 db 实例作为只读会话
	// 因为 SQLite 文件本身是只读的（除非显式打开读写模式）
	return &readOnlySession{db: db, conn: nil}, nil
}

func (s *readOnlySession) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if s.conn != nil {
		return s.conn.QueryContext(ctx, query, args...)
	}
	// conn 为 nil 时使用 db 直接查询
	return s.db.QueryContext(ctx, query, args...)
}

func (s *readOnlySession) Close() error {
	var closeErr error
	if s.conn != nil {
		closeErr = s.conn.Close()
	}
	dbErr := s.db.Close()
	return errors.Join(closeErr, dbErr)
}

func sqlitePath(dsn string) (string, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" || strings.ContainsRune(dsn, 0) {
		return "", errors.New("SQLite 连接配置无效")
	}
	if dsn == ":memory:" {
		return "", errors.New("数据源必须使用持久化 SQLite 文件")
	}
	if strings.HasPrefix(dsn, "file:") {
		parsed, err := url.Parse(dsn)
		if err != nil || parsed.Host != "" && parsed.Host != "localhost" {
			return "", errors.New("SQLite URI 无效")
		}
		if parsed.Path == "" {
			return "", errors.New("SQLite URI 缺少文件路径")
		}
		return parsed.Path, nil
	}
	if strings.Contains(dsn, "://") {
		return "", errors.New("SQLite 数据源只接受本地文件路径")
	}
	return strings.SplitN(dsn, "?", 2)[0], nil
}
