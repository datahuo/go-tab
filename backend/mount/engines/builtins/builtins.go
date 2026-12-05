// Package builtins 是开源产品内置表格引擎的唯一装配清单。
package builtins

import (
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/mount/engines/antd"
	"github.com/go-tab/go-tab/backend/mount/engines/vtable"
)

// NewRegistry 装配开源产品默认支持的表格引擎。
func NewRegistry() (*mount.EngineRegistry, error) {
	return mount.NewEngineRegistry(antd.New(), vtable.New())
}
