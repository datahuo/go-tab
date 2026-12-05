package antd

import (
	"encoding/json"
	"testing"
)

func TestNormalizeConfig(t *testing.T) {
	raw, err := New().NormalizeConfig(json.RawMessage(`{"columns":[{"field":"name"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var config Config
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.PageSize != 20 || config.Size != "middle" || len(config.Columns) != 1 || config.Columns[0].Align != "left" {
		t.Fatalf("unexpected config: %+v", config)
	}
	if _, err := New().NormalizeConfig(json.RawMessage(`{"frozen_columns":1}`)); err == nil {
		t.Fatal("expected cross-engine key to be rejected")
	}
}
