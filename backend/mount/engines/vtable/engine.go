// Package vtable 提供 VTable 引擎的独立配置契约。
package vtable

import (
	"encoding/json"
	"fmt"

	"github.com/go-tab/go-tab/backend/mount/enginecontract"
)

// ID 是 VTable 引擎的稳定标识。
const ID = "vtable"

// Config 只包含 VTable 自己的布局与显示配置。
type Config struct {
	Columns       []enginecontract.Column `json:"columns"`
	FrozenColumns int                     `json:"frozen_columns,omitempty"`
	RowHeight     int                     `json:"row_height,omitempty"`
	Theme         string                  `json:"theme,omitempty"`
}

// Engine 实现 VTable 配置规范化。
type Engine struct{}

// New 返回无状态的 VTable 引擎实现。
func New() enginecontract.Engine { return Engine{} }

func (Engine) ID() string { return ID }

func (Engine) Info() enginecontract.EngineInfo {
	return enginecontract.EngineInfo{
		ID:          ID,
		Name:        "VTable",
		Description: "适合宽表、大数据量与需要冻结列的场景。",
	}
}

// NormalizeConfig 校验 VTable 专属配置并补齐默认值。
func (Engine) NormalizeConfig(raw json.RawMessage) (json.RawMessage, error) {
	var config Config
	if err := enginecontract.DecodeStrict(raw, &config); err != nil {
		return nil, err
	}
	if config.RowHeight == 0 {
		config.RowHeight = 36
	}
	if config.RowHeight < 24 || config.RowHeight > 120 {
		return nil, fmt.Errorf("行高必须在 24–120 之间")
	}
	if config.Theme == "" {
		config.Theme = "light"
	}
	if config.Theme != "light" && config.Theme != "dark" {
		return nil, fmt.Errorf("主题只支持 light、dark")
	}
	if config.FrozenColumns < 0 || (len(config.Columns) > 0 && config.FrozenColumns > len(config.Columns)) {
		return nil, fmt.Errorf("冻结列数不能超过列数")
	}
	if config.Columns == nil {
		config.Columns = make([]enginecontract.Column, 0)
	}
	if err := enginecontract.NormalizeColumns(config.Columns); err != nil {
		return nil, err
	}
	return json.Marshal(config)
}
