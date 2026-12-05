// Package parity 提供 go-tab 与 go-table1 的双仓契约对照工具。
// 它只依赖公开 HTTP 契约，不导入任一产品的业务源码。
package parity

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

const SuiteVersion = "v1"

var (
	TargetGoTab   = "go-tab"
	TargetLegacy  = "go-table1"
	validSlices   = []string{"auth", "datasource", "query", "mount"}
	placeholderRE = regexp.MustCompile(`\{\{([^{}]+)\}\}`)
)

// Suite 是一组可重复执行的中性契约用例。
type Suite struct {
	Version string `json:"version"`
	Cases   []Case `json:"cases"`
}

// Case 描述一个切片内的可对照操作。Input 中的 legacy 字段只供旧仓适配器使用。
type Case struct {
	ID           string         `json:"id"`
	Slice        string         `json:"slice"`
	Operation    string         `json:"operation"`
	Input        map[string]any `json:"input,omitempty"`
	Secrets      []string       `json:"secrets,omitempty"`
	Expect       Expectation    `json:"expect"`
	LegacyExpect *Expectation   `json:"expect_legacy,omitempty"`
}

// Expectation 只声明稳定、可迁移语义，不声明表名、主键或私有字段。
type Expectation struct {
	Outcome        string           `json:"outcome"`
	Identity       string           `json:"identity,omitempty"`
	Name           string           `json:"name,omitempty"`
	Driver         string           `json:"driver,omitempty"`
	Enabled        *bool            `json:"enabled,omitempty"`
	HasSQL         *bool            `json:"has_sql,omitempty"`
	Columns        []string         `json:"columns,omitempty"`
	Rows           []map[string]any `json:"rows,omitempty"`
	Truncated      *bool            `json:"truncated,omitempty"`
	Contains       string           `json:"contains,omitempty"`
	Status         string           `json:"status,omitempty"`
	CredentialLeak *bool            `json:"credential_leak,omitempty"`
}

// Observation 是适配器输出的规范化结果。Outputs 只供同一目标的后续用例引用，不进入报告。
type Observation struct {
	Outcome        string            `json:"outcome"`
	Identity       string            `json:"identity,omitempty"`
	Name           string            `json:"name,omitempty"`
	Driver         string            `json:"driver,omitempty"`
	Enabled        *bool             `json:"enabled,omitempty"`
	HasSQL         *bool             `json:"has_sql,omitempty"`
	Columns        []string          `json:"columns,omitempty"`
	Rows           []map[string]any  `json:"rows,omitempty"`
	Truncated      *bool             `json:"truncated,omitempty"`
	Contains       bool              `json:"contains,omitempty"`
	Status         string            `json:"status,omitempty"`
	CredentialLeak bool              `json:"credential_leak"`
	Outputs        map[string]string `json:"-"`
}

// Variables 保存共享变量与单个目标的前序输出。
type Variables map[string]string

// Expand 替换 {{name}} 占位符；未提供的变量保持原样，便于发现夹具错误。
func Expand(value string, variables Variables) string {
	return placeholderRE.ReplaceAllStringFunc(value, func(match string) string {
		name := strings.TrimSpace(placeholderRE.FindStringSubmatch(match)[1])
		if replacement, ok := variables[name]; ok {
			return replacement
		}
		return match
	})
}

// ExpandCase 返回深拷贝后的用例，避免并发执行时修改共享夹具。
func ExpandCase(test Case, variables Variables) Case {
	expanded := test
	expanded.Input = expandMap(test.Input, variables)
	expanded.Secrets = make([]string, len(test.Secrets))
	for i, secret := range test.Secrets {
		expanded.Secrets[i] = Expand(secret, variables)
	}
	expanded.Expect.Outcome = Expand(test.Expect.Outcome, variables)
	expanded.Expect.Identity = Expand(test.Expect.Identity, variables)
	expanded.Expect.Name = Expand(test.Expect.Name, variables)
	expanded.Expect.Driver = Expand(test.Expect.Driver, variables)
	expanded.Expect.Contains = Expand(test.Expect.Contains, variables)
	expanded.Expect.Status = Expand(test.Expect.Status, variables)
	expanded.Expect.Columns = append([]string(nil), test.Expect.Columns...)
	expanded.Expect.Rows = cloneRows(test.Expect.Rows)
	if test.LegacyExpect != nil {
		expected := *test.LegacyExpect
		expected.Outcome = Expand(expected.Outcome, variables)
		expected.Identity = Expand(expected.Identity, variables)
		expected.Name = Expand(expected.Name, variables)
		expected.Driver = Expand(expected.Driver, variables)
		expected.Contains = Expand(expected.Contains, variables)
		expected.Status = Expand(expected.Status, variables)
		expected.Columns = append([]string(nil), expected.Columns...)
		expected.Rows = cloneRows(expected.Rows)
		expanded.LegacyExpect = &expected
	}
	return expanded
}

func expandMap(input map[string]any, variables Variables) map[string]any {
	if input == nil {
		return nil
	}
	result := make(map[string]any, len(input))
	for key, value := range input {
		result[key] = expandValue(value, variables)
	}
	return result
}

func expandValue(value any, variables Variables) any {
	switch typed := value.(type) {
	case string:
		return Expand(typed, variables)
	case map[string]any:
		return expandMap(typed, variables)
	case []any:
		result := make([]any, len(typed))
		for i, item := range typed {
			result[i] = expandValue(item, variables)
		}
		return result
	default:
		return value
	}
}

// ValidateSuite 校验版本、切片、操作和用例 ID，防止静默跳过契约。
func ValidateSuite(suite Suite) error {
	if suite.Version != SuiteVersion {
		return fmt.Errorf("不支持的契约版本 %q", suite.Version)
	}
	if len(suite.Cases) == 0 {
		return fmt.Errorf("契约用例不能为空")
	}
	seen := make(map[string]struct{}, len(suite.Cases))
	for _, test := range suite.Cases {
		if strings.TrimSpace(test.ID) == "" {
			return fmt.Errorf("契约用例缺少 ID")
		}
		if _, exists := seen[test.ID]; exists {
			return fmt.Errorf("契约用例 ID 重复：%s", test.ID)
		}
		seen[test.ID] = struct{}{}
		if !isValidSlice(test.Slice) {
			return fmt.Errorf("用例 %s 的切片无效：%s", test.ID, test.Slice)
		}
		if !validOperation(test.Slice, test.Operation) {
			return fmt.Errorf("用例 %s 的操作无效：%s/%s", test.ID, test.Slice, test.Operation)
		}
		if strings.TrimSpace(test.Expect.Outcome) == "" {
			return fmt.Errorf("用例 %s 缺少预期结果", test.ID)
		}
		if test.LegacyExpect != nil && strings.TrimSpace(test.LegacyExpect.Outcome) == "" {
			return fmt.Errorf("用例 %s 缺少旧仓预期结果", test.ID)
		}
	}
	return nil
}

func isValidSlice(slice string) bool {
	for _, candidate := range validSlices {
		if slice == candidate {
			return true
		}
	}
	return false
}

func validOperation(slice, operation string) bool {
	switch slice + "/" + operation {
	case "auth/login", "auth/me", "datasource/create", "datasource/list", "datasource/test", "datasource/delete",
		"query/execute", "mount/create", "mount/query", "mount/delete":
		return true
	default:
		return false
	}
}

// MatchExpectation 返回用例预期与观察结果的差异。
func MatchExpectation(expect Expectation, observation Observation) []string {
	var differences []string
	compareString("outcome", expect.Outcome, observation.Outcome, &differences)
	compareOptionalString("identity", expect.Identity, observation.Identity, &differences)
	compareOptionalString("name", expect.Name, observation.Name, &differences)
	compareOptionalString("driver", expect.Driver, observation.Driver, &differences)
	compareOptionalString("status", expect.Status, observation.Status, &differences)
	compareBool("enabled", expect.Enabled, observation.Enabled, &differences)
	compareBool("has_sql", expect.HasSQL, observation.HasSQL, &differences)
	compareBool("truncated", expect.Truncated, observation.Truncated, &differences)
	compareBool("credential_leak", expect.CredentialLeak, boolPtr(observation.CredentialLeak), &differences)
	if len(expect.Columns) > 0 && !reflect.DeepEqual(expect.Columns, observation.Columns) {
		differences = append(differences, fmt.Sprintf("columns: expected %v, got %v", expect.Columns, observation.Columns))
	}
	if expect.Rows != nil && !reflect.DeepEqual(canonicalRows(expect.Rows), canonicalRows(observation.Rows)) {
		differences = append(differences, fmt.Sprintf("rows: expected %s, got %s", mustJSON(expect.Rows), mustJSON(observation.Rows)))
	}
	if expect.Contains != "" && !observation.Contains {
		differences = append(differences, fmt.Sprintf("contains: expected %q", expect.Contains))
	}
	return differences
}

// CompareObservations 对两个目标的稳定语义做差异比较。
func CompareObservations(left, right Observation) []string {
	var differences []string
	compareString("outcome", left.Outcome, right.Outcome, &differences)
	compareString("identity", left.Identity, right.Identity, &differences)
	compareString("name", left.Name, right.Name, &differences)
	compareString("driver", left.Driver, right.Driver, &differences)
	compareString("status", left.Status, right.Status, &differences)
	compareBool("enabled", left.Enabled, right.Enabled, &differences)
	compareBool("has_sql", left.HasSQL, right.HasSQL, &differences)
	compareBool("truncated", left.Truncated, right.Truncated, &differences)
	compareBool("credential_leak", boolPtr(left.CredentialLeak), boolPtr(right.CredentialLeak), &differences)
	if left.Contains != right.Contains {
		differences = append(differences, fmt.Sprintf("contains: %v != %v", left.Contains, right.Contains))
	}
	if !reflect.DeepEqual(left.Columns, right.Columns) {
		differences = append(differences, fmt.Sprintf("columns: %v != %v", left.Columns, right.Columns))
	}
	if !reflect.DeepEqual(canonicalRows(left.Rows), canonicalRows(right.Rows)) {
		differences = append(differences, fmt.Sprintf("rows: %s != %s", mustJSON(left.Rows), mustJSON(right.Rows)))
	}
	return differences
}

func compareString(name, expected, actual string, differences *[]string) {
	if expected != actual {
		*differences = append(*differences, fmt.Sprintf("%s: expected %q, got %q", name, expected, actual))
	}
}

func compareOptionalString(name, expected, actual string, differences *[]string) {
	if expected != "" && expected != actual {
		*differences = append(*differences, fmt.Sprintf("%s: expected %q, got %q", name, expected, actual))
	}
}

func compareBool(name string, expected, actual *bool, differences *[]string) {
	if expected != nil && (actual == nil || *expected != *actual) {
		actualText := "<nil>"
		if actual != nil {
			actualText = fmt.Sprint(*actual)
		}
		*differences = append(*differences, fmt.Sprintf("%s: expected %v, got %s", name, *expected, actualText))
	}
}

func boolPtr(value bool) *bool { return &value }

func cloneRows(rows []map[string]any) []map[string]any {
	if rows == nil {
		return nil
	}
	raw, _ := json.Marshal(rows)
	var result []map[string]any
	_ = json.Unmarshal(raw, &result)
	return result
}

func canonicalRows(rows []map[string]any) string {
	if rows == nil {
		return "null"
	}
	return mustJSON(rows)
}

func mustJSON(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(raw)
}

// SortedSlices 返回确定性排序的切片清单。
func SortedSlices() []string {
	result := append([]string(nil), validSlices...)
	sort.Strings(result)
	return result
}
