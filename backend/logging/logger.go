// Package logging 提供不含请求体、请求头和 SQL 参数的结构化日志。
package logging

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	bearerPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	secretPattern = regexp.MustCompile(`(?i)\b(password|passwd|token|secret|dsn)\b\s*[:=]\s*("[^"]*"|'[^']*'|[^\s,;]+)`)
)

// Redact 移除日志文本中的常见凭据形态。业务代码仍不得主动记录请求体或请求头。
func Redact(value string) string {
	value = bearerPattern.ReplaceAllString(value, "Bearer [REDACTED]")
	return secretPattern.ReplaceAllString(value, "$1=[REDACTED]")
}

// JSONLogger 将受控字段编码为单行 JSON，并串行化写入以避免日志交错。
type JSONLogger struct {
	mu     sync.Mutex
	writer io.Writer
	now    func() time.Time
}

func NewJSONLogger(writer io.Writer) *JSONLogger {
	return &JSONLogger{writer: writer, now: func() time.Time { return time.Now().UTC() }}
}

func (l *JSONLogger) Log(level, message string, fields map[string]any) {
	if l == nil || l.writer == nil {
		return
	}
	entry := make(map[string]any, len(fields)+3)
	entry["timestamp"] = l.now().UTC().Format(time.RFC3339Nano)
	entry["level"] = level
	entry["message"] = Redact(message)
	for key, value := range fields {
		if sensitiveKey(key) {
			entry[key] = "[REDACTED]"
			continue
		}
		entry[key] = sanitizeValue(value)
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.writer.Write(append(data, '\n'))
}

func sanitizeValue(value any) any {
	switch typed := value.(type) {
	case string:
		return Redact(typed)
	case error:
		return Redact(typed.Error())
	case map[string]any:
		copyMap := make(map[string]any, len(typed))
		for key, child := range typed {
			if sensitiveKey(key) {
				copyMap[key] = "[REDACTED]"
				continue
			}
			copyMap[key] = sanitizeValue(child)
		}
		return copyMap
	case []any:
		items := make([]any, len(typed))
		for index, child := range typed {
			items[index] = sanitizeValue(child)
		}
		return items
	default:
		return value
	}
}

func sensitiveKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "password", "passwd", "token", "access_token", "refresh_token", "secret", "client_secret", "dsn", "authorization", "cookie", "sql", "params", "body":
		return true
	default:
		return false
	}
}

// SafeGORMLogger 只记录数据库事件级别、耗时和脱敏错误，不记录 SQL、绑定参数或 DSN。
type SafeGORMLogger struct {
	output        *JSONLogger
	level         logger.LogLevel
	slowThreshold time.Duration
}

func NewSafeGORMLogger(output *JSONLogger, slowThreshold time.Duration) logger.Interface {
	if slowThreshold <= 0 {
		slowThreshold = 200 * time.Millisecond
	}
	return &SafeGORMLogger{output: output, level: logger.Warn, slowThreshold: slowThreshold}
}

func (l *SafeGORMLogger) LogMode(level logger.LogLevel) logger.Interface {
	copyLogger := *l
	copyLogger.level = level
	return &copyLogger
}

func (l *SafeGORMLogger) Info(_ context.Context, message string, _ ...any) {
	if l.level >= logger.Info {
		l.output.Log("info", message, nil)
	}
}

func (l *SafeGORMLogger) Warn(_ context.Context, message string, _ ...any) {
	if l.level >= logger.Warn {
		l.output.Log("warn", message, nil)
	}
}

func (l *SafeGORMLogger) Error(_ context.Context, message string, _ ...any) {
	if l.level >= logger.Error {
		l.output.Log("error", message, nil)
	}
}

func (l *SafeGORMLogger) Trace(_ context.Context, begin time.Time, _ func() (string, int64), err error) {
	elapsed := time.Since(begin)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) && l.level >= logger.Error {
		l.output.Log("error", "database operation failed", map[string]any{"duration_ms": elapsed.Milliseconds()})
	}
	if err == nil && elapsed >= l.slowThreshold && l.level >= logger.Warn {
		l.output.Log("warn", "slow database operation", map[string]any{"duration_ms": elapsed.Milliseconds()})
	}
}

// NormalizeSQL 仅用于错误消息展示，移除多余空白，不返回绑定参数。
func NormalizeSQL(sql string) string {
	return strings.Join(strings.Fields(sql), " ")
}
