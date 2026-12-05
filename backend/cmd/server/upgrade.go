package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/pro"
	"github.com/go-tab/go-tab/backend/product"
)

// runUpgrade 执行可审计的原地升级：备份、core 预检、迁移、校验，最后按显式授权升级 pro。
func runUpgrade(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	backupPath := flags.String("backup", "", "升级前备份路径，必须不存在")
	proEnabled := flags.Bool("pro", false, "同时执行已授权的独立 pro 迁移")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("upgrade 不接受位置参数")
	}
	if *backupPath == "" {
		return errors.New("必须通过 -backup 指定不存在的备份路径")
	}
	if info, err := os.Stat(*dbPath); err != nil || !info.Mode().IsRegular() {
		return errors.New("请先执行 migrate 创建并初始化数据库")
	}
	absoluteDB, err := filepath.Abs(*dbPath)
	if err != nil {
		return err
	}
	absoluteBackup, err := filepath.Abs(*backupPath)
	if err != nil {
		return err
	}
	if absoluteDB == absoluteBackup {
		return errors.New("备份路径不能与数据库路径相同")
	}
	if _, err := os.Stat(*backupPath); !os.IsNotExist(err) {
		return errors.New("备份目标已存在，拒绝覆盖")
	}
	if err := os.MkdirAll(filepath.Dir(*backupPath), 0o700); err != nil {
		return fmt.Errorf("创建备份目录失败: %w", err)
	}

	if *proEnabled {
		if _, err := loadProEntitlement(true, pro.FeatureSavedViews); err != nil {
			return err
		}
	}
	if err := runMigrate([]string{"-db", *dbPath, "-dry-run"}, stdout, stderr); err != nil {
		return fmt.Errorf("core 升级预检失败: %w", err)
	}
	if err := runBackup([]string{"-db", *dbPath, "-output", *backupPath}, stdout, stderr); err != nil {
		return fmt.Errorf("升级前备份失败: %w", err)
	}
	fmt.Fprintf(stdout, "升级前备份已保存：%s\n", *backupPath)

	if err := runMigrate([]string{"-db", *dbPath}, stdout, stderr); err != nil {
		return err
	}
	if *proEnabled {
		if err := runMigratePro([]string{"-db", *dbPath, "-dry-run"}, stdout, stderr); err != nil {
			return err
		}
		if err := runMigratePro([]string{"-db", *dbPath}, stdout, stderr); err != nil {
			return err
		}
	}
	db, err := database.OpenSQLite(*dbPath)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		return fmt.Errorf("升级后 core 校验失败: %w", err)
	}
	if *proEnabled {
		if err := database.Verify(db, pro.SchemaSet()); err != nil {
			return fmt.Errorf("升级后 pro 校验失败: %w", err)
		}
	}
	fmt.Fprintln(stdout, "升级完成；请执行健康检查与只读 smoke test 后再开放流量。")
	return nil
}
