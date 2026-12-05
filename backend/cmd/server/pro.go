package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/go-tab/go-tab/backend/app"
	"github.com/go-tab/go-tab/backend/board"
	boardcontent "github.com/go-tab/go-tab/backend/board/content/builtins"
	procontent "github.com/go-tab/go-tab/backend/board/content/pro"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/pro"
	"github.com/go-tab/go-tab/backend/product"
	"gorm.io/gorm"
)

func loadProEntitlement(enabled bool, features ...string) (pro.Entitlement, error) {
	if !enabled {
		return pro.Entitlement{}, nil
	}
	entitlement, err := pro.Load()
	if err != nil {
		return pro.Entitlement{}, err
	}
	if err := entitlement.Require(features...); err != nil {
		return pro.Entitlement{}, err
	}
	return entitlement, nil
}

func contentPackages(enabled bool) ([]board.Package, error) {
	packages, err := boardcontent.Packages()
	if err != nil {
		return nil, fmt.Errorf("加载开源内容包失败: %w", err)
	}
	if !enabled {
		return packages, nil
	}
	if _, err := loadProEntitlement(true, pro.FeatureBoards); err != nil {
		return nil, err
	}
	proPackages, err := procontent.Packages()
	if err != nil {
		return nil, fmt.Errorf("加载 pro 内容包失败: %w", err)
	}
	return append(packages, proPackages...), nil
}

func proRuntime(db *gorm.DB, enabled bool) (app.Module, *board.Registry, error) {
	packages, err := contentPackages(enabled)
	if err != nil {
		return nil, nil, err
	}
	registry, err := board.NewRegistry(packages...)
	if err != nil {
		return nil, nil, fmt.Errorf("装配看板内容失败: %w", err)
	}
	if !enabled {
		return nil, registry, nil
	}
	if _, err := loadProEntitlement(true, pro.FeatureSavedViews); err != nil {
		return nil, nil, err
	}
	if err := database.Verify(db, pro.SchemaSet()); err != nil {
		return nil, nil, fmt.Errorf("pro 数据库尚未准备好，请先执行 migrate-pro：%w", err)
	}
	module, err := pro.NewModule(db)
	if err != nil {
		return nil, nil, err
	}
	return module, registry, nil
}

func runMigratePro(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("migrate-pro", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	dryRun := flags.Bool("dry-run", false, "只检查 pro 迁移差异，不修改数据库")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("migrate-pro 不接受位置参数")
	}
	if info, err := os.Stat(*dbPath); err != nil || !info.Mode().IsRegular() {
		return errors.New("请先执行 migrate 创建并初始化数据库")
	}
	if _, err := loadProEntitlement(true, pro.FeatureSavedViews); err != nil {
		return err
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
		return fmt.Errorf("请先执行 migrate 并完成校验: %w", err)
	}
	set := pro.SchemaSet()
	report, err := database.Inspect(db, set)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, report.String())
	if *dryRun {
		fmt.Fprintln(stdout, "dry-run 结束，未修改数据库。")
		return nil
	}
	if err := database.Migrate(db, set); err != nil {
		return fmt.Errorf("执行 pro 迁移失败: %w", err)
	}
	if err := database.Verify(db, set); err != nil {
		return fmt.Errorf("pro 迁移后校验失败: %w", err)
	}
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		return fmt.Errorf("pro 迁移后 core 校验失败: %w", err)
	}
	fmt.Fprintln(stdout, "pro 迁移已应用，core 校验通过。")
	return nil
}
