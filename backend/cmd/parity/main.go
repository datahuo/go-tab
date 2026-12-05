package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/parity"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "run":
		err = runShadow(args[1:], stdout, stderr)
	case "switch":
		err = runSwitch(args[1:], stdout, stderr)
	case "rollback":
		err = runRollback(args[1:], stdout, stderr)
	case "status":
		err = runStatus(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "未知命令：%s\n", args[0])
		printUsage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func runShadow(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fixtures := flags.String("fixtures", "schema/parity/v1/cases.json", "中性契约夹具路径")
	goTabURL := flags.String("go-tab-url", "http://127.0.0.1:8080/api", "go-tab API 根地址")
	legacyURL := flags.String("legacy-url", "http://127.0.0.1:9006/go-table1/v2/api", "go-table1 API 根地址")
	goTabToken := flags.String("go-tab-token", "", "可选的 go-tab 预置 token")
	legacyToken := flags.String("legacy-token", "", "可选的 go-table1 预置 token")
	adminPassword := flags.String("admin-password", "", "两仓共用的脱敏验收管理员密码")
	sqlitePath := flags.String("sqlite-path", "", "用例 SQLite 文件；省略时创建临时库")
	output := flags.String("output", "", "JSON 报告路径；省略时写入 stdout")
	runID := flags.String("run-id", "", "用例运行 ID；省略时自动生成")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("run 不接受位置参数")
	}
	password := strings.TrimSpace(*adminPassword)
	if password == "" {
		password = strings.TrimSpace(os.Getenv("GO_TAB_PARITY_ADMIN_PASSWORD"))
	}
	if password == "" {
		return errors.New("必须通过 -admin-password 或 GO_TAB_PARITY_ADMIN_PASSWORD 提供验收密码")
	}
	if *runID == "" {
		*runID = fmt.Sprintf("%d", time.Now().UnixNano())
	}

	cleanup, resolvedSQLite, err := prepareSQLite(*sqlitePath)
	if err != nil {
		return err
	}
	defer cleanup()

	suite, err := parity.LoadSuite(*fixtures)
	if err != nil {
		return err
	}
	goTab, err := parity.NewGoTabTarget(*goTabURL, *goTabToken)
	if err != nil {
		return err
	}
	legacy, err := parity.NewLegacyTarget(*legacyURL, *legacyToken)
	if err != nil {
		return err
	}
	shared := parity.Variables{
		"RUN_ID":         *runID,
		"SQLITE_PATH":    resolvedSQLite,
		"ADMIN_PASSWORD": password,
		"DS_PASSWORD":    "parity-secret-" + *runID,
	}
	report, err := (parity.Runner{Targets: []parity.Target{goTab, legacy}, Shared: shared}).Run(context.Background(), suite)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if *output != "" {
		if err := os.MkdirAll(filepath.Dir(*output), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*output, raw, 0o600); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "影子执行报告：%s\n", *output)
	} else {
		_, _ = stdout.Write(raw)
	}
	if !report.Passed {
		return errors.New("双仓契约对照失败")
	}
	return nil
}

func runSwitch(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("switch", flag.ContinueOnError)
	flags.SetOutput(stderr)
	statePath := flags.String("state", "data/parity-switch.json", "切换状态文件")
	slice := flags.String("slice", "", "auth|datasource|query|mount")
	target := flags.String("target", "", "go-tab|go-table1")
	reason := flags.String("reason", "", "切换原因")
	if err := flags.Parse(args); err != nil {
		return err
	}
	state, err := (parity.SwitchStore{Path: *statePath}).Switch(*slice, *target, *reason)
	if err != nil {
		return err
	}
	return writeJSON(stdout, state)
}

func runRollback(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("rollback", flag.ContinueOnError)
	flags.SetOutput(stderr)
	statePath := flags.String("state", "data/parity-switch.json", "切换状态文件")
	slice := flags.String("slice", "", "auth|datasource|query|mount")
	reason := flags.String("reason", "", "回滚原因")
	if err := flags.Parse(args); err != nil {
		return err
	}
	state, err := (parity.SwitchStore{Path: *statePath}).Rollback(*slice, *reason)
	if err != nil {
		return err
	}
	return writeJSON(stdout, state)
}

func runStatus(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	flags.SetOutput(stderr)
	statePath := flags.String("state", "data/parity-switch.json", "切换状态文件")
	if err := flags.Parse(args); err != nil {
		return err
	}
	state, err := (parity.SwitchStore{Path: *statePath}).Load()
	if err != nil {
		return err
	}
	return writeJSON(stdout, state)
}

func prepareSQLite(path string) (func(), string, error) {
	var directory string
	if strings.TrimSpace(path) == "" {
		var err error
		directory, err = os.MkdirTemp("", "go-tab-parity-*")
		if err != nil {
			return nil, "", err
		}
		path = filepath.Join(directory, "fixture.sqlite.db")
	}
	cleanup := func() {
		if directory != "" {
			_ = os.RemoveAll(directory)
		}
	}
	db, err := database.OpenSQLite(path)
	if err != nil {
		cleanup()
		return nil, "", err
	}
	sqlDB, err := db.DB()
	if err != nil {
		cleanup()
		return nil, "", err
	}
	if err := db.Exec("CREATE TABLE IF NOT EXISTS parity_seed (id INTEGER PRIMARY KEY, value TEXT NOT NULL)").Error; err != nil {
		_ = sqlDB.Close()
		cleanup()
		return nil, "", err
	}
	if err := db.Exec("INSERT OR REPLACE INTO parity_seed (id, value) VALUES (1, 'seed')").Error; err != nil {
		_ = sqlDB.Close()
		cleanup()
		return nil, "", err
	}
	if err := sqlDB.Close(); err != nil {
		cleanup()
		return nil, "", err
	}
	return cleanup, path, nil
}

func writeJSON(output io.Writer, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, string(raw))
	return err
}

func printUsage(output io.Writer) {
	fmt.Fprintln(output, "用法：parity <run|switch|rollback|status> [选项]")
	fmt.Fprintln(output, "  run      -fixtures <path> -go-tab-url <url> -legacy-url <url> [-output <report.json>]")
	fmt.Fprintln(output, "  switch   -state <path> -slice <auth|datasource|query|mount> -target <go-tab|go-table1>")
	fmt.Fprintln(output, "  rollback -state <path> -slice <auth|datasource|query|mount>")
	fmt.Fprintln(output, "  status   -state <path>")
}
