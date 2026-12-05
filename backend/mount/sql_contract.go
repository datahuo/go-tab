package mount

// 下列包装把既有 SQL 安全契约提供给持久化查询执行器，避免复制解析规则。
func NormalizeSQL(sql string) (string, error) { return normalizeSQL(sql) }
func BindNamedParams(sql string, params map[string]any) (string, []any, error) {
	return bindNamedParams(sql, params)
}
func ValidParamName(name string) bool                               { return paramNamePattern.MatchString(name) }
func NormalizeParams(params map[string]any) (map[string]any, error) { return normalizeParams(params) }
func ResultColumnType(databaseType string) string                   { return resultColumnType(databaseType) }
func NormalizeQueryValue(value any) any                             { return normalizeQueryValue(value) }
