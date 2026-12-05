package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/app"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/board"
	"github.com/go-tab/go-tab/backend/catalog"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/devtools"
	"github.com/go-tab/go-tab/backend/externalsvc"
	"github.com/go-tab/go-tab/backend/logging"
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/mount/engines/builtins"
	"github.com/go-tab/go-tab/backend/observability"
	"github.com/go-tab/go-tab/backend/operations"
	"github.com/go-tab/go-tab/backend/pro"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"github.com/go-tab/go-tab/backend/workspace"
)

var version = "dev"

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
	case "version":
		fmt.Fprintf(stdout, "go-tab %s\n", version)
		return 0
	case "migrate":
		err = runMigrate(args[1:], stdout, stderr)
	case "migrate-pro":
		err = runMigratePro(args[1:], stdout, stderr)
	case "migrate-content":
		err = runMigrateContent(args[1:], stdout, stderr)
	case "backup":
		err = runBackup(args[1:], stdout, stderr)
	case "restore":
		err = runRestore(args[1:], stdout, stderr)
	case "upgrade":
		err = runUpgrade(args[1:], stdout, stderr)
	case "serve":
		err = runServe(args[1:], stderr)
	case "bootstrap-admin":
		err = runBootstrapAdmin(args[1:], stdout)
	case "reset-admin-password":
		err = runResetAdminPassword(args[1:], stdout)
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

func runMigrate(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	dryRun := flags.Bool("dry-run", false, "只检查迁移差异，不修改数据库")
	baseline := flags.Bool("baseline", false, "为已存在且结构一致的业务表补建版本台账")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("migrate 不接受位置参数")
	}
	if *dryRun && *baseline {
		return errors.New("-dry-run 与 -baseline 不能同时使用")
	}

	set := product.SchemaSet()
	if *dryRun && *dbPath != ":memory:" {
		if _, err := os.Stat(*dbPath); os.IsNotExist(err) {
			// 使用内存库执行同一套 Inspect，避免 dry-run 表清单与 SchemaSet 真源漂移。
			probe, err := database.OpenSQLite(":memory:")
			if err != nil {
				return err
			}
			probeSQLDB, err := probe.DB()
			if err != nil {
				return err
			}
			report, inspectErr := database.Inspect(probe, set)
			closeErr := probeSQLDB.Close()
			if inspectErr != nil {
				return inspectErr
			}
			if closeErr != nil {
				return closeErr
			}
			fmt.Fprint(stdout, report.String())
			fmt.Fprintln(stdout, "dry-run 结束，未修改数据库。")
			return nil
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

	report, err := database.Inspect(db, set)
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, report.String())
	if *dryRun {
		fmt.Fprintln(stdout, "dry-run 结束，未修改数据库。")
		return nil
	}
	if *baseline {
		if err := database.Baseline(db, set); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "版本基线已建立。")
	} else {
		if err := database.Migrate(db, set); err != nil {
			return fmt.Errorf("执行迁移失败: %w", err)
		}
		fmt.Fprintln(stdout, "迁移已应用。")
	}
	if err := database.Verify(db, set); err != nil {
		return fmt.Errorf("迁移后校验失败: %w", err)
	}
	fmt.Fprintln(stdout, "迁移后校验通过。")
	return nil
}

func runMigrateContent(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("migrate-content", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	packageID := flags.String("package", "", "只安装指定内容包；省略时安装全部内置包")
	dryRun := flags.Bool("dry-run", false, "只检查内容安装差异，不修改数据库")
	proEnabled := flags.Bool("pro", false, "显式授权后包含 pro 私有内容包")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("migrate-content 不接受位置参数")
	}
	if *dbPath == ":memory:" {
		return errors.New("migrate-content 需要文件型 SQLite 数据库")
	}
	if info, err := os.Stat(*dbPath); err != nil || !info.Mode().IsRegular() {
		return errors.New("请先执行 migrate 创建并初始化数据库")
	}
	packages, err := contentPackages(*proEnabled)
	if err != nil {
		return fmt.Errorf("加载内置内容包失败: %w", err)
	}
	selected := make([]board.Package, 0, len(packages))
	for _, pkg := range packages {
		if *packageID == "" || pkg.Manifest.ID == *packageID {
			selected = append(selected, pkg)
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("未知内容包：%s", *packageID)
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
	if *proEnabled {
		if err := database.Verify(db, pro.SchemaSet()); err != nil {
			return fmt.Errorf("请先执行 migrate-pro 并完成校验: %w", err)
		}
	}
	for _, pkg := range selected {
		plan, err := board.InspectInstall(db, pkg)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "内容包 %s v%d：缺失 %d 项，冲突 %d 项\n", plan.PackageID, plan.Version, len(plan.Missing), len(plan.Mismatched))
		for _, item := range plan.Missing {
			fmt.Fprintf(stdout, "  待安装 %s\n", item)
		}
		for _, item := range plan.Mismatched {
			fmt.Fprintf(stdout, "  冲突 %s\n", item)
		}
		if len(plan.Mismatched) > 0 {
			return fmt.Errorf("内容包 %s 与现有数据冲突", plan.PackageID)
		}
		if !*dryRun {
			plan, err = board.ApplyInstall(db, pkg)
			if err != nil {
				return err
			}
			if !plan.Ready {
				return fmt.Errorf("内容包 %s 安装后仍未就绪", plan.PackageID)
			}
			fmt.Fprintf(stdout, "内容包 %s 安装完成。\n", plan.PackageID)
		}
	}
	if *dryRun {
		fmt.Fprintln(stdout, "dry-run 结束，未修改数据库。")
	}
	return nil
}

func runBootstrapAdmin(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
	flags.SetOutput(stdout)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	username := flags.String("username", "admin", "初始管理员用户名")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("bootstrap-admin 不接受位置参数")
	}
	password := os.Getenv("GO_TAB_ADMIN_PASSWORD")
	if password == "" {
		return errors.New("必须通过 GO_TAB_ADMIN_PASSWORD 提供初始管理员密码")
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
		return fmt.Errorf("请先执行 migrate: %w", err)
	}
	service, err := auth.NewService(db, auth.Options{})
	if err != nil {
		return err
	}
	if err := service.BootstrapAdmin(*username, password); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "初始管理员已创建；环境变量中的密码不会写入日志。")
	return nil
}

func runResetAdminPassword(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("reset-admin-password", flag.ContinueOnError)
	flags.SetOutput(stdout)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	username := flags.String("username", "admin", "待重置口令的管理员用户名")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("reset-admin-password 不接受位置参数")
	}
	password := os.Getenv("GO_TAB_ADMIN_PASSWORD")
	if password == "" {
		return errors.New("必须通过 GO_TAB_ADMIN_PASSWORD 提供新密码")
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
		return fmt.Errorf("请先执行 migrate: %w", err)
	}
	service, err := auth.NewService(db, auth.Options{})
	if err != nil {
		return err
	}
	if err := service.ResetAdminPassword(*username, password); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "管理员口令已重置，旧会话已吊销；环境变量中的密码不会写入日志。")
	return nil
}

func runServe(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/go_tab.db", "SQLite 数据库文件路径")
	frontendDir := flags.String("frontend", "frontend/dist", "前端构建产物目录")
	addr := flags.String("addr", "127.0.0.1:8080", "监听地址")
	proEnabled := flags.Bool("pro", false, "显式授权后装配 pro 模块与私有内容包")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("serve 不接受位置参数")
	}
	if err := validateFrontend(*frontendDir); err != nil {
		return err
	}

	output := logging.NewJSONLogger(stderr)
	db, err := database.OpenSQLiteWithLogger(*dbPath, logging.NewSafeGORMLogger(output, 200*time.Millisecond))
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		return fmt.Errorf("数据库尚未准备好，请先执行 migrate：%w", err)
	}

	registry, err := builtins.NewRegistry()
	if err != nil {
		return fmt.Errorf("装配表格引擎失败: %w", err)
	}
	driverRegistry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		return fmt.Errorf("装配数据源驱动失败: %w", err)
	}
	authModule, err := auth.NewModule(db, auth.Options{})
	if err != nil {
		return err
	}
	queryModule, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: driverRegistry})
	if err != nil {
		return err
	}
	dataSourceModule, err := datasource.NewModule(db, datasource.ServiceOptions{
		DriverRegistry: driverRegistry,
		SourceUsage:    queryModule.Service().SourceUsage,
	})
	if err != nil {
		return err
	}
	catalogModule, err := catalog.NewModule(catalog.ServiceOptions{Sources: dataSourceModule.Service(), Registry: driverRegistry})
	if err != nil {
		return err
	}
	proModule, boardRegistry, err := proRuntime(db, *proEnabled)
	if err != nil {
		return err
	}
	boardModule, err := board.NewModule(boardRegistry, queryModule.Service())
	if err != nil {
		return err
	}
	module, err := mount.NewModule(db, mount.ServiceOptions{EngineRegistry: registry})
	if err != nil {
		return err
	}
	operationsService, err := operations.NewService(db, nil)
	if err != nil {
		return err
	}
	operationsModule, err := operations.NewModule(operationsService)
	if err != nil {
		return err
	}
	workspaceModule, err := workspace.NewModule(db)
	if err != nil {
		return err
	}
	devtoolsService, err := devtools.NewService(db, devtools.Options{
		DBTarget:      *dbPath,
		Version:       version,
		SchemaVersion: product.SchemaSet().Version,
	})
	if err != nil {
		return err
	}
	devtoolsModule, err := devtools.NewModule(devtoolsService)
	if err != nil {
		return err
	}
	externalService, err := externalsvc.NewService(externalsvc.Options{})
	if err != nil {
		return err
	}
	externalServiceModule, err := externalsvc.NewModule(externalService)
	if err != nil {
		return err
	}
	modules := []app.Module{authModule, dataSourceModule, catalogModule, queryModule, boardModule, module, operationsModule, workspaceModule, devtoolsModule, externalServiceModule}
	if proModule != nil {
		modules = append(modules, proModule)
	}
	metrics := observability.NewMetrics()
	metrics.SetDatabaseUp(true)
	application, err := app.New(app.Options{
		Engine: gin.New(),
		Middleware: []gin.HandlerFunc{
			observability.Middleware(output, metrics),
			observability.Recovery(output),
			authModule.Middleware("/api/auth/login", "/api/health"),
			observability.AuditMiddleware(operationsService, output),
		},
		Modules: modules,
		CoreRoutes: func(engine *gin.Engine) error {
			engine.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })
			engine.GET("/api/health", observability.HealthHandler(db, metrics))
			engine.GET("/api/metrics", auth.Require("ops.manage", ""), metrics.Handler())
			return nil
		},
	})
	if err != nil {
		return err
	}
	application.Engine.NoRoute(spaHandler(*frontendDir))

	server := &http.Server{
		Addr:              *addr,
		Handler:           application.Engine,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe() }()
	fmt.Fprintf(stderr, "go-tab 已启动：http://%s\n", *addr)

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("关闭服务失败: %w", err)
		}
		return nil
	}
}

func printUsage(output io.Writer) {
	fmt.Fprintln(output, "用法：go-tab <version|migrate|migrate-pro|migrate-content|backup|restore|upgrade|serve|bootstrap-admin|reset-admin-password> [选项]")
	fmt.Fprintln(output, "  version         输出版本信息")
	fmt.Fprintln(output, "  migrate         -db <path> [-dry-run|-baseline]")
	fmt.Fprintln(output, "  migrate-pro     -db <path> [-dry-run]（要求 GO_TAB_PRO_ENTITLEMENT）")
	fmt.Fprintln(output, "  migrate-content -db <path> [-package <id>] [-dry-run] [-pro]")
	fmt.Fprintln(output, "  backup          -db <path> -output <backup-path>")
	fmt.Fprintln(output, "  restore         -db <new-target-path> -input <backup-path>")
	fmt.Fprintln(output, "  upgrade         -db <path> -backup <new-backup-path> [-pro]")
	fmt.Fprintln(output, "  serve    -db <path> -frontend <dir> -addr <host:port> [-pro]")
	fmt.Fprintln(output, "  bootstrap-admin -db <path> [-username <name>]")
	fmt.Fprintln(output, "  reset-admin-password -db <path> [-username <name>]（要求 GO_TAB_ADMIN_PASSWORD）")
}
