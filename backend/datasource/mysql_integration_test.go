package datasource_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/go-tab/go-tab/backend/catalog"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/product"
	"github.com/go-tab/go-tab/backend/query"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMySQLIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GO_TAB_TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("GO_TAB_TEST_MYSQL_DSN 未设置；CI 使用隔离 MySQL 8.4 go_tab_test 数据库")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil || config.DBName != "go_tab_test" {
		t.Fatal("GO_TAB_TEST_MYSQL_DSN 必须指向隔离的 go_tab_test 数据库")
	}
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	external, err := registry.Open(context.Background(), "mysql", dsn)
	if err != nil {
		t.Fatal("连接隔离 MySQL 测试库失败")
	}
	table := fmt.Sprintf("go_tab_driver_%d", time.Now().UnixNano())
	view := table + "_view"
	index := "idx_" + table + "_name"
	if _, err := external.ExecContext(context.Background(), "CREATE TABLE "+table+" (id INT PRIMARY KEY, name VARCHAR(64) NOT NULL COMMENT 'display name', amount DECIMAL(10,2) NULL, KEY "+index+" (name)) COMMENT 'catalog table'"); err != nil {
		_ = external.Close()
		t.Fatal("创建 MySQL 测试表失败")
	}
	t.Cleanup(func() {
		if os.Getenv("GO_TAB_TEST_MYSQL_KEEP_FIXTURE") != "1" {
			_, _ = external.ExecContext(context.Background(), "DROP VIEW IF EXISTS "+view)
			_, _ = external.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table)
		}
		_ = external.Close()
	})
	if _, err := external.ExecContext(context.Background(), "CREATE VIEW "+view+" AS SELECT id, name FROM "+table); err != nil {
		_ = external.Close()
		t.Fatal("创建 MySQL 测试视图失败")
	}
	if _, err := external.ExecContext(context.Background(), "INSERT INTO "+table+" (id, name, amount) VALUES (1,'alpha',1.25),(2,'beta',2.50),(3,'gamma',NULL)"); err != nil {
		t.Fatal("写入 MySQL 测试数据失败")
	}

	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	db = db.Session(&gorm.Session{Logger: logger.New(logWriter{buffer: &logs}, logger.Config{SlowThreshold: 0, LogLevel: logger.Info})})
	sourceService, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(config.Addr)
	if err != nil {
		t.Fatal("MySQL 测试地址无效")
	}
	connection := datasource.Connection{
		Host: host, Port: mustPort(port),
		Database: config.DBName, Username: config.User, Password: config.Passwd,
	}
	source, err := sourceService.Create(datasource.WriteRequest{Name: "MySQL integration", Driver: "mysql", Connection: &connection})
	if err != nil {
		t.Fatal("结构化创建 MySQL 数据源失败")
	}
	if result, err := sourceService.Test(context.Background(), source.ID); err != nil || result.Status != "ok" {
		t.Fatalf("MySQL 连接测试失败: %+v %v", result, err)
	}
	disabled := false
	updated, err := sourceService.Update(source.ID, datasource.WriteRequest{
		Name: source.Name, Driver: "mysql", Connection: &datasource.Connection{}, Enabled: &disabled,
	})
	if err != nil || updated.Enabled {
		t.Fatalf("保留密码并停用失败: %+v %v", updated, err)
	}
	enabled := true
	if _, err := sourceService.Update(source.ID, datasource.WriteRequest{
		Name: source.Name, Driver: "mysql", Connection: &datasource.Connection{}, Enabled: &enabled,
	}); err != nil {
		t.Fatalf("恢复 MySQL 数据源失败: %v", err)
	}
	if _, err := sourceService.Test(context.Background(), source.ID); err != nil {
		t.Fatalf("空密码编辑后连接测试失败: %v", err)
	}

	catalogService, err := catalog.NewService(catalog.ServiceOptions{Sources: sourceService, Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	catalogView, err := catalogService.Object(context.Background(), source.ID, "go_tab_test", table, "table")
	if err != nil {
		t.Fatalf("读取真实 MySQL 目录失败: %v", err)
	}
	if catalogView.Comment != "catalog table" || len(catalogView.Columns) != 3 || len(catalogView.Indexes) != 2 {
		t.Fatalf("MySQL 目录摘要不完整: %+v", catalogView)
	}
	if !catalogView.Columns[0].PrimaryKey || catalogView.Columns[1].Nullable || catalogView.Columns[1].Comment != "display name" || !catalogView.Columns[2].Nullable {
		t.Fatalf("MySQL 目录列元数据不正确: %+v", catalogView.Columns)
	}
	foundIndex := false
	for _, item := range catalogView.Indexes {
		if item.Name == index && len(item.Columns) == 1 && item.Columns[0] == "name" {
			foundIndex = true
		}
	}
	if !foundIndex {
		t.Fatalf("MySQL 目录索引列缺失: %+v", catalogView.Indexes)
	}
	if _, err := catalogService.Object(context.Background(), source.ID, "go_tab_test", view, "view"); err != nil {
		t.Fatalf("读取真实 MySQL 视图失败: %v", err)
	}

	queryService, err := query.NewService(db, query.ServiceOptions{DriverRegistry: registry, MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		sql  string
		rows int
	}{
		{name: "select", sql: "SELECT id, name FROM " + table + " ORDER BY id", rows: 2},
		{name: "cte", sql: "WITH selected AS (SELECT id FROM " + table + ") SELECT id FROM selected ORDER BY id", rows: 2},
	} {
		view, err := queryService.Create(query.WriteRequest{Name: test.name, DataSourceID: source.ID, SQL: test.sql})
		if err != nil {
			t.Fatalf("创建 %s 查询失败: %v", test.name, err)
		}
		result, err := queryService.Execute(context.Background(), view.ID, nil)
		if err != nil || len(result.Rows) != test.rows || !result.Truncated {
			t.Fatalf("%s 执行失败: rows=%d truncated=%v err=%v", test.name, len(result.Rows), result.Truncated, err)
		}
	}
	parameterized, err := queryService.Create(query.WriteRequest{
		Name: "parameter", DataSourceID: source.ID, SQL: "SELECT name FROM " + table + " WHERE id = :id",
		ParamSchema: map[string]query.Parameter{"id": {Type: "number", Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := queryService.Execute(context.Background(), parameterized.ID, map[string]any{"id": float64(2)})
	if err != nil || len(result.Rows) != 1 || result.Rows[0]["name"] != "beta" {
		t.Fatalf("MySQL 参数查询失败: %+v %v", result, err)
	}
	for _, sql := range []string{"DELETE FROM " + table, "SELECT 1; DELETE FROM " + table} {
		if _, err := queryService.Create(query.WriteRequest{Name: "rejected", DataSourceID: source.ID, SQL: sql}); err == nil {
			t.Fatalf("应拒绝写 SQL 或多语句: %s", sql)
		}
	}
	fast, err := query.NewService(db, query.ServiceOptions{DriverRegistry: registry, Timeout: 150 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	slow, err := fast.Create(query.WriteRequest{Name: "timeout", DataSourceID: source.ID, SQL: "SELECT SLEEP(1) AS value"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fast.Execute(context.Background(), slow.ID, nil); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("MySQL 超时应被拒绝，got %v", err)
	}
	if logs.String() != "" && strings.Contains(logs.String(), config.Passwd) {
		t.Fatal("MySQL 密码泄露到数据库日志")
	}
	for _, view := range []query.View{parameterized, slow} {
		if err := queryService.Delete(view.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"select", "cte"} {
		view, err := queryService.GetByName(name)
		if err != nil || queryService.Delete(view.ID) != nil {
			t.Fatalf("清理查询定义 %s 失败: %v", name, err)
		}
	}
	if err := sourceService.Delete(source.ID); err != nil {
		t.Fatalf("删除 MySQL 数据源失败: %v", err)
	}
	if _, err := sourceService.Get(source.ID); !errors.Is(err, datasource.ErrNotFound) {
		t.Fatalf("删除后读取错误: %v", err)
	}
}

func mustPort(address string) int {
	_, value, _ := strings.Cut(address, ":")
	var port int
	_, _ = fmt.Sscan(value, &port)
	return port
}
