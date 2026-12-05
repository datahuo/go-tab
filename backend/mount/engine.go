package mount

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/go-tab/go-tab/backend/mount/enginecontract"
)

// Engine 与 EngineInfo 从稳定契约包转出，产品模块无需依赖具体引擎实现。
type Engine = enginecontract.Engine
type EngineInfo = enginecontract.EngineInfo

var engineIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// EngineRegistry 持有当前产品实际装配的表格引擎。
type EngineRegistry struct {
	mu      sync.RWMutex
	engines map[string]Engine
}

// NewEngineRegistry 创建注册表并注册初始引擎；重复 ID 会立即失败。
func NewEngineRegistry(engines ...Engine) (*EngineRegistry, error) {
	registry := &EngineRegistry{engines: make(map[string]Engine, len(engines))}
	for _, engine := range engines {
		if err := registry.Register(engine); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

// Register 登记一个引擎，不修改已有注册项。
func (r *EngineRegistry) Register(engine Engine) error {
	if r == nil {
		return fmt.Errorf("引擎注册表未初始化")
	}
	if engine == nil {
		return fmt.Errorf("表格引擎不能为 nil")
	}
	id := engine.ID()
	if !engineIDPattern.MatchString(id) {
		return fmt.Errorf("表格引擎 ID %q 必须为 1–32 位小写字母、数字或连字符", id)
	}
	info := engine.Info()
	if info.ID != id {
		return fmt.Errorf("表格引擎 %q 的元数据 ID 不一致：%q", id, info.ID)
	}
	if strings.TrimSpace(info.Name) == "" {
		return fmt.Errorf("表格引擎 %q 缺少显示名称", id)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.engines == nil {
		r.engines = make(map[string]Engine)
	}
	if _, exists := r.engines[id]; exists {
		return fmt.Errorf("表格引擎重复注册：%s", id)
	}
	r.engines[id] = engine
	return nil
}

// Engines 返回按 ID 确定性排序的引擎元数据副本。
func (r *EngineRegistry) Engines() []EngineInfo {
	if r == nil {
		return []EngineInfo{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]EngineInfo, 0, len(r.engines))
	for id, engine := range r.engines {
		info := engine.Info()
		info.ID = id
		items = append(items, info)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

// Has 判断引擎是否已在当前产品装配。
func (r *EngineRegistry) Has(id string) bool {
	_, ok := r.engine(id)
	return ok
}

// NormalizeConfig 把配置交给对应引擎校验；未知引擎和未知字段均拒绝。
func (r *EngineRegistry) NormalizeConfig(id string, raw json.RawMessage) (json.RawMessage, error) {
	engine, ok := r.engine(id)
	if !ok {
		return nil, invalid("不支持的表格引擎：%s", id)
	}
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		raw = json.RawMessage(`{}`)
	}
	normalized, err := engine.NormalizeConfig(raw)
	if err != nil {
		return nil, invalid("%s 配置无效：%v", engine.Info().Name, err)
	}
	if !json.Valid(normalized) {
		return nil, invalid("%s 返回了无效配置", engine.Info().Name)
	}
	return normalized, nil
}

func (r *EngineRegistry) engine(id string) (Engine, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	engine, ok := r.engines[id]
	return engine, ok
}
