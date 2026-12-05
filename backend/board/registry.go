package board

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/go-tab/go-tab/backend/query"
)

type Registry struct {
	packages []Package
	byID     map[string]Package
}

func NewRegistry(packages ...Package) (*Registry, error) {
	if len(packages) == 0 {
		return nil, errors.New("至少注册一个看板内容包")
	}
	registry := &Registry{packages: make([]Package, 0, len(packages)), byID: make(map[string]Package, len(packages))}
	orders := make(map[int]string, len(packages))
	queryNames := make(map[string]string)
	sourceNames := make(map[string]string)
	for _, input := range packages {
		pkg, err := normalizePackage(input)
		if err != nil {
			return nil, err
		}
		if previous, exists := registry.byID[pkg.Manifest.ID]; exists {
			return nil, fmt.Errorf("看板 ID 重复：%s 与 %s", previous.Manifest.ID, pkg.Manifest.ID)
		}
		if previous, exists := orders[pkg.Manifest.Order]; exists {
			return nil, fmt.Errorf("看板排序重复：%s 与 %s", previous, pkg.Manifest.ID)
		}
		orders[pkg.Manifest.Order] = pkg.Manifest.ID
		if previous, exists := sourceNames[pkg.DataSource.Name]; exists {
			return nil, fmt.Errorf("内容数据源名称重复：%s 与 %s", previous, pkg.DataSource.Name)
		}
		sourceNames[pkg.DataSource.Name] = pkg.Manifest.ID
		for _, seed := range pkg.Queries {
			if previous, exists := queryNames[seed.Name]; exists {
				return nil, fmt.Errorf("内容查询名称重复：%s 与 %s", previous, seed.Name)
			}
			queryNames[seed.Name] = pkg.Manifest.ID
		}
		registry.packages = append(registry.packages, pkg)
		registry.byID[pkg.Manifest.ID] = pkg
	}
	sort.Slice(registry.packages, func(i, j int) bool {
		if registry.packages[i].Manifest.Order == registry.packages[j].Manifest.Order {
			return registry.packages[i].Manifest.ID < registry.packages[j].Manifest.ID
		}
		return registry.packages[i].Manifest.Order < registry.packages[j].Manifest.Order
	})
	return registry, nil
}

func (r *Registry) Packages() []Package {
	if r == nil {
		return []Package{}
	}
	return append([]Package(nil), r.packages...)
}

func (r *Registry) Manifests() []Manifest {
	items := make([]Manifest, 0, len(r.packages))
	for _, pkg := range r.packages {
		items = append(items, pkg.Manifest)
	}
	return items
}

func (r *Registry) Package(id string) (Package, bool) {
	pkg, ok := r.byID[id]
	return pkg, ok
}

func normalizePackage(pkg Package) (Package, error) {
	manifest := pkg.Manifest
	if !validID(manifest.ID) {
		return Package{}, fmt.Errorf("看板 ID 无效：%q", manifest.ID)
	}
	if manifest.Version <= 0 {
		return Package{}, fmt.Errorf("看板 %s 的版本必须大于 0", manifest.ID)
	}
	if strings.TrimSpace(manifest.Name) == "" || strings.TrimSpace(manifest.Description) == "" {
		return Package{}, fmt.Errorf("看板 %s 缺少名称或说明", manifest.ID)
	}
	if !validPermission(manifest.RequiredPermission) {
		return Package{}, fmt.Errorf("看板 %s 的权限码无效：%q", manifest.ID, manifest.RequiredPermission)
	}
	if len(manifest.Widgets) == 0 {
		return Package{}, fmt.Errorf("看板 %s 至少需要一个组件", manifest.ID)
	}
	if strings.TrimSpace(pkg.DataSource.Name) == "" {
		return Package{}, fmt.Errorf("看板 %s 缺少内容数据源名称", manifest.ID)
	}
	queryKeys := make(map[string]string, len(pkg.Queries))
	for i, seed := range pkg.Queries {
		if !validID(seed.Key) {
			return Package{}, fmt.Errorf("看板 %s 的查询 key 无效：%q", manifest.ID, seed.Key)
		}
		if _, exists := queryKeys[seed.Key]; exists {
			return Package{}, fmt.Errorf("看板 %s 的查询 key 重复：%s", manifest.ID, seed.Key)
		}
		if seed.Name != QueryName(manifest.ID, seed.Key) {
			return Package{}, fmt.Errorf("看板 %s 的查询 %s 名称必须为 %s", manifest.ID, seed.Key, QueryName(manifest.ID, seed.Key))
		}
		normalized, err := query.NormalizeWrite(query.WriteRequest{
			Name: seed.Name, Description: seed.Description, DataSourceID: 1,
			SQL: seed.SQL, ParamSchema: seed.ParamSchema,
		})
		if err != nil {
			return Package{}, fmt.Errorf("看板 %s 的查询 %s 无效: %w", manifest.ID, seed.Key, err)
		}
		seed.Description = normalized.Description
		seed.SQL = normalized.SQL
		seed.ParamSchema = normalized.ParamSchema
		pkg.Queries[i] = seed
		queryKeys[seed.Key] = seed.Name
	}
	widgetIDs := make(map[string]bool, len(manifest.Widgets))
	widgetOrders := make(map[int]string, len(manifest.Widgets))
	for _, widget := range manifest.Widgets {
		if !validID(widget.ID) || widgetIDs[widget.ID] {
			return Package{}, fmt.Errorf("看板 %s 的组件 ID 无效或重复：%q", manifest.ID, widget.ID)
		}
		if previous, exists := widgetOrders[widget.Order]; exists {
			return Package{}, fmt.Errorf("看板 %s 的组件排序重复：%s 与 %s", manifest.ID, previous, widget.ID)
		}
		widgetIDs[widget.ID] = true
		widgetOrders[widget.Order] = widget.ID
		if widget.Type != WidgetMetric && widget.Type != WidgetTable {
			return Package{}, fmt.Errorf("看板 %s 的组件 %s 类型无效：%q", manifest.ID, widget.ID, widget.Type)
		}
		if strings.TrimSpace(widget.Title) == "" {
			return Package{}, fmt.Errorf("看板 %s 的组件 %s 缺少标题", manifest.ID, widget.ID)
		}
		if _, ok := queryKeys[widget.Binding.QueryKey]; !ok {
			return Package{}, fmt.Errorf("看板 %s 的组件 %s 绑定了未知查询：%s", manifest.ID, widget.ID, widget.Binding.QueryKey)
		}
	}
	sort.Slice(manifest.Widgets, func(i, j int) bool {
		if manifest.Widgets[i].Order == manifest.Widgets[j].Order {
			return manifest.Widgets[i].ID < manifest.Widgets[j].ID
		}
		return manifest.Widgets[i].Order < manifest.Widgets[j].Order
	})
	pkg.Manifest = manifest
	return pkg, nil
}

func QueryName(boardID, queryKey string) string {
	return boardID + ":" + queryKey
}

func validID(value string) bool {
	if len(value) == 0 || len(value) > 64 || value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			continue
		}
		return false
	}
	return true
}

func validPermission(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !validID(part) {
			return false
		}
	}
	return true
}
