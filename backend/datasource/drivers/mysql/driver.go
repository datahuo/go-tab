// Package mysql 提供 MySQL 8.x 数据源驱动。
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

const ID = "mysql"

type Driver struct{}

func New() drivercontract.Driver { return Driver{} }

func (Driver) ID() string { return ID }

func (Driver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{
		ID: ID, Name: "MySQL", Description: "连接 MySQL 8.x，使用只读事务执行查询。", SupportsCatalog: true,
		Fields: []drivercontract.ConnectionField{
			{Name: "host", Label: "主机", Type: "text", Required: true, Placeholder: "127.0.0.1"},
			{Name: "port", Label: "端口", Type: "number", Required: true, Placeholder: "3306"},
			{Name: "database", Label: "数据库", Type: "text", Required: true},
			{Name: "username", Label: "用户名", Type: "text", Required: true},
			{Name: "password", Label: "密码", Type: "password", Required: true},
		},
	}
}

func (Driver) BuildDSN(connection drivercontract.Connection, previousDSN string) (string, error) {
	host := strings.TrimSpace(connection.Host)
	database := strings.TrimSpace(connection.Database)
	username := strings.TrimSpace(connection.Username)
	port := connection.Port
	var previous *mysql.Config
	if previousDSN != "" {
		parsed, err := mysql.ParseDSN(previousDSN)
		if err != nil {
			return "", errors.New("保留 MySQL 连接配置失败")
		}
		previous = parsed
	}
	if host == "" && previous != nil {
		host = previous.Addr
		host, _, _ = net.SplitHostPort(host)
	}
	if database == "" && previous != nil {
		database = previous.DBName
	}
	if username == "" && previous != nil {
		username = previous.User
	}
	if port == 0 && previous != nil {
		_, parsedPort, err := net.SplitHostPort(previous.Addr)
		if err == nil {
			port, _ = strconv.Atoi(parsedPort)
		}
	}
	if port == 0 {
		port = 3306
	}
	if host == "" || database == "" || username == "" {
		return "", errors.New("MySQL 主机、数据库和用户名不能为空")
	}
	if port < 1 || port > 65535 {
		return "", errors.New("MySQL 端口必须在 1–65535 之间")
	}
	password := connection.Password
	if password == "" {
		if previous == nil {
			return "", errors.New("MySQL 密码不能为空")
		}
		password = previous.Passwd
	}
	config := mysql.NewConfig()
	config.User = username
	config.Passwd = password
	config.Net = "tcp"
	config.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	config.DBName = database
	config.ParseTime = true
	config.Loc = time.UTC
	config.Timeout = 5 * time.Second
	config.ReadTimeout = 5 * time.Second
	config.WriteTimeout = 5 * time.Second
	config.MultiStatements = false
	return config.FormatDSN(), nil
}

func (Driver) ValidateDSN(dsn string) error {
	config, err := mysql.ParseDSN(dsn)
	if err != nil || config.DBName == "" || config.User == "" || config.Addr == "" {
		return errors.New("MySQL 连接配置无效")
	}
	if config.MultiStatements {
		return errors.New("MySQL 数据源不允许多语句")
	}
	return nil
}

func (Driver) Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if err := (Driver{}).ValidateDSN(dsn); err != nil {
		return nil, err
	}
	db, err := sql.Open(ID, dsn)
	if err != nil {
		return nil, errors.New("打开 MySQL 数据源失败")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, errors.New("连接 MySQL 数据源失败")
	}
	return db, nil
}

type readOnlySession struct {
	db   *sql.DB
	conn *sql.Conn
	tx   *sql.Tx
}

func (Driver) OpenReadOnly(ctx context.Context, dsn string) (drivercontract.ReadOnlySession, error) {
	db, err := (Driver{}).Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, errors.New("获取 MySQL 只读连接失败")
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		_ = conn.Close()
		_ = db.Close()
		return nil, fmt.Errorf("启用 MySQL 只读事务失败: %w", err)
	}
	return &readOnlySession{db: db, conn: conn, tx: tx}, nil
}

func (s *readOnlySession) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.tx.QueryContext(ctx, query, args...)
}

func (s *readOnlySession) Close() error {
	rollbackErr := s.tx.Rollback()
	connErr := s.conn.Close()
	dbErr := s.db.Close()
	if rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
		return errors.Join(rollbackErr, connErr, dbErr)
	}
	return errors.Join(connErr, dbErr)
}
