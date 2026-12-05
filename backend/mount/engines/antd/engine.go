// Package antd 提供 Antd Table 引擎的独立配置契约。
package antd

import (
	"encoding/json"
	"fmt"

	"github.com/go-tab/go-tab/backend/mount/enginecontract"
)

// ID 是 Antd Table 引擎的稳定标识。
const ID = "antd-table"

// Config 只包含 Antd Table 自己的布局与显示配置。
type Config struct {
	Columns  []enginecontract.Column `json:"columns"`
	PageSize int                     `json:"page_size,omitempty"`
	Bordered bool                    `json:"bordered,omitempty"`
	Striped  bool                    `json:"striped,omitempty"`
	Size     string                  `json:"size,omitempty"`
}

// Engine 实现 Antd Table 配置规范化。
type Engine struct{}

// New 返回无状态的 Antd Table 引擎实现。
func New() enginecontract.Engine { return Engine{} }

func (Engine) ID() string { return ID }

func (Engine) Info() enginecontract.EngineInfo {
	return enginecontract.EngineInfo{
		ID:          ID,
		Name:        "Antd Table",
		Description: "适合管理后台、常规列表和服务端分页预览。",
	}
}

// NormalizeConfig 校验 Antd Table 专属配置并补齐默认值。
func (Engine) NormalizeConfig(raw json.RawMessage) (json.RawMessage, error) {
	var config Config
	if err := enginecontract.DecodeStrict(raw, &config); err != nil {
		return nil, err
	}
	if config.PageSize == 0 {
		config.PageSize = 20
	}
	if config.PageSize < 1 || config.PageSize > 1000 {
		return nil, fmt.Errorf("每页行数必须在 1–1000 之间")
	}
	if config.Size == "" {
		config.Size = "middle"
	}
	if config.Size != "small" && config.Size != "middle" && config.Size != "large" {
		return nil, fmt.Errorf("尺寸只支持 small、middle、large")
	}
	if config.Columns == nil {
		config.Columns = make([]enginecontract.Column, 0)
	}
	if err := enginecontract.NormalizeColumns(config.Columns); err != nil {
		return nil, err
	}
	return json.Marshal(config)
}
