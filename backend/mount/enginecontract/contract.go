// Package enginecontract 定义表格引擎与数据挂载之间的最小配置契约。
package enginecontract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Column 是引擎共享的显示列契约；布局配置由各引擎自行定义。
type Column struct {
	Field  string `json:"field"`
	Title  string `json:"title"`
	Width  int    `json:"width,omitempty"`
	Align  string `json:"align,omitempty"`
	Format string `json:"format,omitempty"`
}

// EngineInfo 是展示给管理端的引擎元数据。
type EngineInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Engine 实现一种表格引擎的配置校验，不依赖 Gin、数据库或前端。
type Engine interface {
	ID() string
	Info() EngineInfo
	NormalizeConfig(json.RawMessage) (json.RawMessage, error)
}

// DecodeStrict 拒绝未知字段和尾随 JSON 值，避免跨引擎兼容键重新混入。
func DecodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("只能包含一个 JSON 对象")
		}
		return err
	}
	return nil
}

// NormalizeColumns 统一字段、默认值和显示属性校验。
func NormalizeColumns(columns []Column) error {
	seen := make(map[string]struct{}, len(columns))
	for i := range columns {
		column := &columns[i]
		column.Field = strings.TrimSpace(column.Field)
		column.Title = strings.TrimSpace(column.Title)
		column.Align = strings.TrimSpace(column.Align)
		column.Format = strings.TrimSpace(column.Format)
		if column.Field == "" {
			return errors.New("列字段不能为空")
		}
		if _, exists := seen[column.Field]; exists {
			return fmt.Errorf("列字段重复：%s", column.Field)
		}
		seen[column.Field] = struct{}{}
		if column.Title == "" {
			column.Title = column.Field
		}
		if column.Width < 0 || column.Width > 2000 {
			return fmt.Errorf("列 %s 的宽度必须在 0–2000 之间", column.Field)
		}
		if column.Align == "" {
			column.Align = "left"
		}
		if column.Align != "left" && column.Align != "center" && column.Align != "right" {
			return fmt.Errorf("列 %s 的对齐只支持 left、center、right", column.Field)
		}
		if column.Format == "" {
			column.Format = "text"
		}
		switch column.Format {
		case "text", "number", "currency", "percent", "datetime":
		default:
			return fmt.Errorf("列 %s 的格式不受支持：%s", column.Field, column.Format)
		}
	}
	return nil
}
