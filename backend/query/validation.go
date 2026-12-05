package query

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-tab/go-tab/backend/mount"
)

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// NormalizeWrite 校验并规范化持久化查询，内容包安装与普通查询 API 共用同一契约。
func NormalizeWrite(request WriteRequest) (WriteRequest, error) {
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	if request.Name == "" || len([]rune(request.Name)) > 120 {
		return WriteRequest{}, invalid("查询名称必须为 1–120 个字符")
	}
	if len([]rune(request.Description)) > 2000 {
		return WriteRequest{}, invalid("查询说明不能超过 2000 个字符")
	}
	if request.DataSourceID == 0 {
		return WriteRequest{}, invalid("必须选择数据源")
	}
	sql, err := mount.NormalizeSQL(request.SQL)
	if err != nil {
		return WriteRequest{}, invalid("%v", err)
	}
	request.SQL = sql
	schema := make(map[string]Parameter, len(request.ParamSchema))
	for name, parameter := range request.ParamSchema {
		if !mount.ValidParamName(name) {
			return WriteRequest{}, invalid("参数名 %q 无效", name)
		}
		parameter.Type = strings.ToLower(strings.TrimSpace(parameter.Type))
		switch parameter.Type {
		case "string", "number", "boolean", "null":
		default:
			return WriteRequest{}, invalid("参数 %q 的类型必须为 string、number、boolean 或 null", name)
		}
		if parameter.HasDefault && !validParameterType(parameter.Type, parameter.Default) {
			return WriteRequest{}, invalid("参数 %q 的默认值与类型不匹配", name)
		}
		schema[name] = parameter
	}
	// 使用占位值绑定，确保 SQL 引用的每个参数都在 schema 中声明。
	placeholders := make(map[string]any, len(schema))
	for name := range schema {
		placeholders[name] = nil
	}
	if _, _, err := mount.BindNamedParams(sql, placeholders); err != nil {
		return WriteRequest{}, invalid("%v", err)
	}
	request.ParamSchema = schema
	return request, nil
}

func validParameterType(kind string, value any) bool {
	if value == nil {
		return kind == "null"
	}
	switch value.(type) {
	case string:
		return kind == "string"
	case bool:
		return kind == "boolean"
	case float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return kind == "number"
	default:
		return false
	}
}

// MarshalParameterSchema 按持久化 JSON 契约编码参数 schema，并保留显式 null 默认值。
func MarshalParameterSchema(schema map[string]Parameter) (string, error) {
	plain := make(map[string]map[string]any, len(schema))
	for name, parameter := range schema {
		value := map[string]any{"type": parameter.Type, "required": parameter.Required}
		if parameter.HasDefault {
			value["default"] = parameter.Default
		}
		plain[name] = value
	}
	data, err := json.Marshal(plain)
	return string(data), err
}

// SameParameterSchema 按 JSON 值比较参数 schema，避免 YAML 与 JSON 数字类型差异造成误报。
func SameParameterSchema(stored string, expected map[string]Parameter) bool {
	encoded, err := MarshalParameterSchema(expected)
	if err != nil {
		return false
	}
	var actualValue, expectedValue any
	if json.Unmarshal([]byte(stored), &actualValue) != nil || json.Unmarshal([]byte(encoded), &expectedValue) != nil {
		return false
	}
	return reflect.DeepEqual(actualValue, expectedValue)
}
