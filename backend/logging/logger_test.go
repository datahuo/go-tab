package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-tab/go-tab/backend/logging"
)

func TestJSONLoggerRedactsSecretsAndSensitiveKeys(t *testing.T) {
	var output bytes.Buffer
	logger := logging.NewJSONLogger(&output)
	logger.Log("info", "Authorization: Bearer abc.def password=topsecret", map[string]any{
		"nested": map[string]any{"token": "secret-value", "safe": "visible"},
		"dsn":    "file:test.db",
		"error":  errors.New("token=abc"),
	})
	data := output.String()
	for _, secret := range []string{"abc.def", "topsecret", "secret-value", "file:test.db"} {
		if strings.Contains(data, secret) {
			t.Fatalf("secret leaked: %s in %s", secret, data)
		}
	}
	if !strings.Contains(data, "[REDACTED]") || !strings.Contains(data, "visible") {
		t.Fatalf("unexpected log: %s", data)
	}
	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("not single-line JSON: %v", err)
	}
}

func TestSafeGORMLoggerNeverRecordsSQLOrParameters(t *testing.T) {
	var output bytes.Buffer
	logger := logging.NewSafeGORMLogger(logging.NewJSONLogger(&output), time.Second)
	logger.Info(context.Background(), "sql=%s values=%v", "SELECT secret", "password")
	logger.Trace(context.Background(), time.Now().Add(-2*time.Second), func() (string, int64) { return "SELECT secret", 1 }, nil)
	data := output.String()
	if strings.Contains(data, "SELECT") || strings.Contains(data, "password") || strings.Contains(data, "values") {
		t.Fatalf("database details leaked: %s", data)
	}
	if !strings.Contains(data, "slow database operation") {
		t.Fatalf("slow event missing: %s", data)
	}
}
