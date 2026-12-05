package devtools

import (
	"testing"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := database.OpenSQLite(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Exec("CREATE TABLE sample_table (id INTEGER PRIMARY KEY, name TEXT NOT NULL, score INTEGER DEFAULT 0)").Error)
	require.NoError(t, db.Exec("CREATE VIEW sample_view AS SELECT id, name FROM sample_table").Error)
	require.NoError(t, db.Exec("INSERT INTO sample_table (name, score) VALUES ('a', 1), ('b', 2)").Error)
	return db
}

func TestRuntimeReturnsDiagnosticsWithoutSecrets(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/go_tab.db", Version: "1.0.0", SchemaVersion: 7, StartedAt: time.Now().UTC().Add(-time.Hour)})
	require.NoError(t, err)

	info := service.Runtime()
	assert.Equal(t, "1.0.0", info.Version)
	assert.Equal(t, "/tmp/go_tab.db", info.DatabaseTarget)
	assert.Equal(t, "sqlite", info.DatabaseDriver)
	assert.Equal(t, 7, info.SchemaVersion)
	assert.Greater(t, info.UptimeSeconds, int64(0))
	assert.NotEmpty(t, info.GoVersion)
	assert.NotEmpty(t, info.OS)
	assert.NotEmpty(t, info.Arch)
	assert.Greater(t, info.PID, 0)
}

func TestRuntimeRejectsNilDB(t *testing.T) {
	_, err := NewService(nil, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	assert.Error(t, err)
}

func TestRuntimeRejectsInvalidSchemaVersion(t *testing.T) {
	db := newTestDB(t)
	_, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 0})
	assert.Error(t, err)
}

func TestTablesListsTablesAndViewsWithRowCounts(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	require.NoError(t, err)

	items, err := service.Tables()
	require.NoError(t, err)

	byName := map[string]TableInfo{}
	for _, item := range items {
		byName[item.Name] = item
	}
	table, ok := byName["sample_table"]
	require.True(t, ok)
	assert.Equal(t, "table", table.Type)
	assert.Equal(t, int64(2), table.Rows)

	view, ok := byName["sample_view"]
	require.True(t, ok)
	assert.Equal(t, "view", view.Type)
}

func TestTablesExcludesSQLiteInternalTables(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	require.NoError(t, err)

	items, err := service.Tables()
	require.NoError(t, err)
	for _, item := range items {
		assert.NotContains(t, item.Name, "sqlite_")
	}
}

func TestColumnsReturnsSchemaForExistingTable(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	require.NoError(t, err)

	columns, err := service.Columns("sample_table")
	require.NoError(t, err)
	require.Len(t, columns, 3)

	byName := map[string]ColumnInfo{}
	for _, column := range columns {
		byName[column.Name] = column
	}
	id := byName["id"]
	assert.Equal(t, "INTEGER", id.Type)
	assert.False(t, id.Nullable)
	assert.Equal(t, 1, id.PrimaryKey)

	name := byName["name"]
	assert.Equal(t, "TEXT", name.Type)
	assert.False(t, name.Nullable)

	score := byName["score"]
	assert.True(t, score.Nullable)
	assert.Equal(t, "0", score.DefaultValue)
}

func TestColumnsRejectsUnsafeIdentifiers(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	require.NoError(t, err)

	for _, name := range []string{"", "sample; DROP TABLE x", "sample' OR '1'='1", "1bad"} {
		_, err := service.Columns(name)
		assert.ErrorIs(t, err, ErrInvalidTable, "identifier %q should be rejected", name)
	}
}

func TestColumnsReturnsNotFoundForMissingTable(t *testing.T) {
	db := newTestDB(t)
	service, err := NewService(db, Options{DBTarget: "/tmp/x.db", Version: "1.0.0", SchemaVersion: 7})
	require.NoError(t, err)

	_, err = service.Columns("does_not_exist")
	assert.ErrorIs(t, err, ErrTableNotFound)
}

func TestIsSafeIdentifier(t *testing.T) {
	for _, name := range []string{"sample_table", "users", "data_mounts", "_private"} {
		assert.True(t, isSafeIdentifier(name), "%q should be safe", name)
	}
	for _, name := range []string{"", "1bad", "has space", "has;drop", "a'b", "a.b"} {
		assert.False(t, isSafeIdentifier(name), "%q should be rejected", name)
	}
}
