package mount

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// ValidationError 表示可以由调用方修正的输入错误。
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

var paramNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// quotedParamPattern 用于识别字符串字面量内「疑似未绑定」的 :name 占位符。
var quotedParamPattern = regexp.MustCompile(`:([A-Za-z_][A-Za-z0-9_]*)`)

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

func normalizeWrite(request WriteRequest, registry *EngineRegistry) (WriteRequest, error) {
	request.Name = strings.TrimSpace(request.Name)
	request.Description = strings.TrimSpace(request.Description)
	request.Engine = strings.TrimSpace(request.Engine)
	if request.Name == "" {
		return WriteRequest{}, invalid("挂载名称不能为空")
	}
	if len([]rune(request.Name)) > 120 {
		return WriteRequest{}, invalid("挂载名称不能超过 120 个字符")
	}
	if len([]rune(request.Description)) > 2000 {
		return WriteRequest{}, invalid("挂载说明不能超过 2000 个字符")
	}
	if !registry.Has(request.Engine) {
		return WriteRequest{}, invalid("不支持的表格引擎：%s", request.Engine)
	}

	sql, err := normalizeSQL(request.SQL)
	if err != nil {
		return WriteRequest{}, err
	}
	request.SQL = sql

	params, err := normalizeParams(request.Params)
	if err != nil {
		return WriteRequest{}, err
	}
	request.Params = params

	config, err := registry.NormalizeConfig(request.Engine, request.Config)
	if err != nil {
		return WriteRequest{}, err
	}
	request.Config = config
	return request, nil
}

type sqlToken struct {
	word  string
	depth int
}

func normalizeSQL(sql string) (string, error) {
	sql = strings.TrimSpace(sql)
	if strings.HasSuffix(sql, ";") {
		sql = strings.TrimSpace(strings.TrimSuffix(sql, ";"))
	}
	if sql == "" {
		return "", invalid("查询 SQL 不能为空")
	}

	sanitized, tokens, err := scanSQL(sql)
	if err != nil {
		return "", invalid("查询 SQL 无效：%v", err)
	}
	// ${...} 不是 MySQL/SQLite 的合法语法；原样执行会把模板字面量当数据静默返回，必须显式拒绝。
	if strings.Contains(sanitized, "${") {
		return "", invalid("SQL 含未替换的模板占位符 ${...}；请改用 :name 参数绑定（字符串内的占位符需连同外层引号一起替换）")
	}
	if len(tokens) == 0 || (tokens[0].word != "select" && tokens[0].word != "with") {
		return "", invalid("查询 SQL 只允许 SELECT 或 WITH ... SELECT")
	}
	if tokens[0].word == "with" {
		hasTopLevelSelect := false
		for _, token := range tokens[1:] {
			switch token.word {
			case "insert", "update", "delete", "replace", "attach", "detach", "pragma", "vacuum":
				return "", invalid("WITH 查询不能包含写操作或管理语句")
			case "select":
				if token.depth == 0 {
					hasTopLevelSelect = true
				}
			}
		}
		if !hasTopLevelSelect {
			return "", invalid("WITH 查询必须以 SELECT 结束")
		}
	}
	return sanitized, nil
}

// scanSQL 去除注释并识别语句边界；字符串和引用标识符内的分号保留为普通字符。
func scanSQL(sql string) (string, []sqlToken, error) {
	const (
		code = iota
		singleQuoted
		doubleQuoted
		backtickQuoted
		bracketQuoted
		lineComment
		blockComment
	)
	state := code
	depth := 0
	semicolons := 0
	semicolonPos := 0
	var clean strings.Builder
	var tokens []sqlToken
	var word strings.Builder
	wordDepth := 0

	flushWord := func() {
		if word.Len() > 0 {
			tokens = append(tokens, sqlToken{word: strings.ToLower(word.String()), depth: wordDepth})
			word.Reset()
		}
	}
	for i := 0; i < len(sql); i++ {
		char := sql[i]
		next := byte(0)
		if i+1 < len(sql) {
			next = sql[i+1]
		}
		switch state {
		case code:
			switch {
			case char == '\'':
				state = singleQuoted
				clean.WriteByte(char)
			case char == '"':
				state = doubleQuoted
				clean.WriteByte(char)
			case char == '`':
				state = backtickQuoted
				clean.WriteByte(char)
			case char == '[':
				state = bracketQuoted
				clean.WriteByte(char)
			case char == '-' && next == '-':
				state = lineComment
				clean.WriteByte(' ')
				clean.WriteByte(' ')
				i++
			case char == '/' && next == '*':
				state = blockComment
				clean.WriteByte(' ')
				clean.WriteByte(' ')
				i++
			case char == '#':
				// MySQL 方言行注释；SQLite 中字符串外的 # 本身非法，统一按注释处理是安全的。
				state = lineComment
				clean.WriteByte(' ')
			case char == ';':
				// 先记录位置，扫描结束后再判定：仅允许「末尾唯一分号（其后只有空白/注释）」。
				flushWord()
				semicolons++
				if semicolons == 1 {
					semicolonPos = clean.Len()
				}
				clean.WriteByte(char)
			case isWord(char):
				if word.Len() == 0 {
					wordDepth = depth
				}
				word.WriteByte(char)
				clean.WriteByte(char)
			case char == '(':
				flushWord()
				depth++
				clean.WriteByte(char)
			case char == ')':
				flushWord()
				if depth > 0 {
					depth--
				}
				clean.WriteByte(char)
			default:
				flushWord()
				clean.WriteByte(char)
			}
		case singleQuoted, doubleQuoted, backtickQuoted:
			clean.WriteByte(char)
			if char == '\\' && state == singleQuoted && i+1 < len(sql) {
				i++
				clean.WriteByte(sql[i])
				continue
			}
			if char == '\'' && state == singleQuoted || char == '"' && state == doubleQuoted || char == '`' && state == backtickQuoted {
				if next == char {
					i++
					clean.WriteByte(next)
				} else {
					state = code
				}
			}
		case bracketQuoted:
			clean.WriteByte(char)
			if char == ']' {
				state = code
			}
		case lineComment:
			if char == '\n' {
				state = code
				clean.WriteByte(char)
			} else {
				clean.WriteByte(' ')
			}
		case blockComment:
			clean.WriteByte(' ')
			if char == '*' && next == '/' {
				clean.WriteByte(' ')
				i++
				state = code
			}
		}
	}
	if state != code && state != lineComment {
		return "", nil, errors.New("字符串、标识符或块注释未闭合")
	}
	flushWord()
	if semicolons > 0 {
		cleaned := clean.String()
		if semicolons > 1 || strings.TrimSpace(cleaned[semicolonPos+1:]) != "" {
			return "", nil, errors.New("只允许一条查询语句")
		}
		// 末尾分号合法：剔除分号及其后的空白（注释已被替换为空白）。
		clean.Reset()
		clean.WriteString(strings.TrimRight(cleaned[:semicolonPos], " \t\r\n"))
	}
	return clean.String(), tokens, nil
}

func isWord(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '_' || char == '$'
}

func bindNamedParams(sql string, params map[string]any) (string, []any, error) {
	var bound strings.Builder
	args := make([]any, 0, len(params))
	for i := 0; i < len(sql); i++ {
		char := sql[i]
		if char == ':' && i+1 < len(sql) && isParamStart(sql[i+1]) {
			end := i + 2
			for end < len(sql) && isParamPart(sql[end]) {
				end++
			}
			name := sql[i+1 : end]
			value, exists := params[name]
			if !exists {
				return "", nil, invalid("查询参数缺失：%s", name)
			}
			bound.WriteByte('?')
			args = append(args, value)
			i = end - 1
			continue
		}
		bound.WriteByte(char)
		if char != '\'' && char != '"' && char != '`' && char != '[' {
			continue
		}
		closing := char
		if char == '[' {
			closing = ']'
		}
		contentStart := i + 1
		for i+1 < len(sql) {
			i++
			next := sql[i]
			bound.WriteByte(next)
			if next == closing {
				if i+1 < len(sql) && sql[i+1] == closing {
					i++
					bound.WriteByte(sql[i])
					continue
				}
				break
			}
		}
		// 已声明的参数写在字符串字面量内不会被绑定，会静默返回字面量；显式拒绝并提示去掉外层引号。
		if (char == '\'' || char == '"') && contentStart <= i {
			for _, match := range quotedParamPattern.FindAllStringSubmatch(sql[contentStart:i], -1) {
				if _, declared := params[match[1]]; declared {
					return "", nil, invalid("参数 :%s 写在字符串字面量内不会被绑定；如需绑定请去掉外层引号", match[1])
				}
			}
		}
	}
	return bound.String(), args, nil
}

func isParamStart(char byte) bool {
	return char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char == '_'
}

func isParamPart(char byte) bool {
	return isParamStart(char) || char >= '0' && char <= '9'
}

func normalizeParams(params map[string]any) (map[string]any, error) {
	normalized := make(map[string]any, len(params))
	for key, value := range params {
		if !paramNamePattern.MatchString(key) {
			return nil, invalid("参数名 %q 无效", key)
		}
		if !scalarParam(value) {
			return nil, invalid("参数 %q 只支持字符串、数字、布尔值或 null", key)
		}
		normalized[key] = value
	}
	return normalized, nil
}

func scalarParam(value any) bool {
	if value == nil {
		return true
	}
	switch reflect.TypeOf(value).Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}
