// Package app 提供公开核心与产品增量模块的装配契约。
package app

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Module 是产品增量模块的最小契约。
type Module interface {
	Name() string
	RegisterRoutes(*gin.Engine) error
}

// Migration 是显式执行的数据库迁移项。
type Migration interface {
	Name() string
	Apply(*gorm.DB) error
}

// MigrationModule 是可选能力：需要数据库迁移的模块额外实现该接口。
type MigrationModule interface {
	Module
	Migrations() []Migration
}

// Options 控制核心路由、产品模块和中间件的装配。
type Options struct {
	Engine     *gin.Engine
	CoreRoutes func(*gin.Engine) error
	Modules    []Module
	Middleware []gin.HandlerFunc
}

// Application 持有已装配的 Gin 引擎与模块列表。
type Application struct {
	Engine  *gin.Engine
	modules []Module
}

// New 校验模块并装配应用。模块按声明顺序注册，重复名称会立即失败。
func New(opts Options) (*Application, error) {
	modules, err := normalizeModules(opts.Modules)
	if err != nil {
		return nil, err
	}

	engine := opts.Engine
	if engine == nil {
		engine = gin.Default()
	}
	if len(opts.Middleware) > 0 {
		engine.Use(opts.Middleware...)
	}
	if opts.CoreRoutes != nil {
		if err := opts.CoreRoutes(engine); err != nil {
			return nil, fmt.Errorf("register core routes: %w", err)
		}
	}
	for _, module := range modules {
		if err := module.RegisterRoutes(engine); err != nil {
			return nil, fmt.Errorf("register module %q: %w", module.Name(), err)
		}
	}

	return &Application{Engine: engine, modules: modules}, nil
}

// Modules 返回装配时注册的模块副本。
func (a *Application) Modules() []Module {
	return append([]Module(nil), a.modules...)
}

func normalizeModules(modules []Module) ([]Module, error) {
	normalized := make([]Module, 0, len(modules))
	seen := make(map[string]struct{}, len(modules))
	for _, module := range modules {
		if module == nil {
			return nil, fmt.Errorf("app module 不能为 nil")
		}
		name := strings.TrimSpace(module.Name())
		if name == "" {
			return nil, fmt.Errorf("app module 名称不能为空")
		}
		if _, exists := seen[name]; exists {
			return nil, fmt.Errorf("app module 名称重复：%s", name)
		}
		seen[name] = struct{}{}
		normalized = append(normalized, module)
	}
	return normalized, nil
}
