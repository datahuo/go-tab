package vtable

import (
	"encoding/json"
	"testing"
)

func TestNormalizeConfig(t *testing.T) {
	raw, err := New().NormalizeConfig(json.RawMessage(`{"columns":[{"field":"id"}],"frozen_columns":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var config Config
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.RowHeight != 36 || config.Theme != "light" || config.FrozenColumns != 1 || config.Columns[0].Title != "id" {
		t.Fatalf("unexpected config: %+v", config)
	}
	if _, err := New().NormalizeConfig(json.RawMessage(`{"page_size":20}`)); err == nil {
		t.Fatal("expected cross-engine key to be rejected")
	}
}
