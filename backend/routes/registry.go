// Package routes 提供外部管理路由域的注册与确定性装配。
package routes

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// MinOrder 是外部管理路由域的起始顺序。核心域保留 0–999，外部域从 1000 起编排。
const MinOrder = 1000

// Registrar 注册一个外部管理路由域。
type Registrar func(protected *gin.RouterGroup)

// Domain 是已注册的管理路由域。
type Domain struct {
	Name  string
	Order int
}

// Registry 持有管理路由域注册表，可独立创建用于测试或嵌套应用。
type Registry struct {
	mu      sync.RWMutex
	domains map[string]routeDomain
}

type routeDomain struct {
	name     string
	order    int
	register Registrar
}

var defaultRegistry = NewRegistry()

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{domains: make(map[string]routeDomain)}
}

// Register 登记外部管理路由域。名称或顺序重复时 panic。
func Register(name string, order int, register Registrar) {
	defaultRegistry.Register(name, order, register)
}

// Register 登记外部管理路由域。名称或顺序重复时 panic。
func (r *Registry) Register(name string, order int, register Registrar) {
	name = strings.TrimSpace(name)
	if name == "" {
		panic("routes: 管理路由域名称不能为空")
	}
	if register == nil {
		panic(fmt.Sprintf("routes: 管理路由域 %q 的 registrar 不能为空", name))
	}
	if order < MinOrder {
		panic(fmt.Sprintf("routes: 管理路由域 %q 的顺序必须 >= %d", name, MinOrder))
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for _, domain := range r.domains {
		if domain.name == name {
			panic(fmt.Sprintf("routes: 管理路由域重复注册: %s", name))
		}
		if domain.order == order {
			panic(fmt.Sprintf("routes: 管理路由域顺序重复: %d(%s / %s)", order, domain.name, name))
		}
	}
	r.domains[name] = routeDomain{name: name, order: order, register: register}
}

// Domains 返回按确定性顺序排列的域副本。
func (r *Registry) Domains() []Domain {
	r.mu.RLock()
	defer r.mu.RUnlock()

	domains := make([]routeDomain, 0, len(r.domains))
	for _, domain := range r.domains {
		domains = append(domains, domain)
	}
	sort.Slice(domains, func(i, j int) bool {
		if domains[i].order == domains[j].order {
			return domains[i].name < domains[j].name
		}
		return domains[i].order < domains[j].order
	})

	result := make([]Domain, len(domains))
	for i, domain := range domains {
		result[i] = Domain{Name: domain.name, Order: domain.order}
	}
	return result
}

// Apply 按确定性顺序把已注册域装配到 basePath 下。
func (r *Registry) Apply(engine *gin.Engine, basePath string, middleware ...gin.HandlerFunc) {
	group := engine.Group(basePath)
	group.Use(middleware...)

	r.mu.RLock()
	domains := make([]routeDomain, 0, len(r.domains))
	for _, domain := range r.domains {
		domains = append(domains, domain)
	}
	r.mu.RUnlock()
	sort.Slice(domains, func(i, j int) bool {
		if domains[i].order == domains[j].order {
			return domains[i].name < domains[j].name
		}
		return domains[i].order < domains[j].order
	})
	for _, domain := range domains {
		domain.register(group)
	}
}

// Apply 使用默认注册表装配外部管理路由域。
func Apply(engine *gin.Engine, basePath string, middleware ...gin.HandlerFunc) {
	defaultRegistry.Apply(engine, basePath, middleware...)
}
