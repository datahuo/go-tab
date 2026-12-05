package mount

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/go-tab/go-tab/backend/mount/enginecontract"
)

type stubEngine struct {
	info      EngineInfo
	normalize func(json.RawMessage) (json.RawMessage, error)
}

func (e stubEngine) ID() string       { return e.info.ID }
func (e stubEngine) Info() EngineInfo { return e.info }
func (e stubEngine) NormalizeConfig(raw json.RawMessage) (json.RawMessage, error) {
	if e.normalize == nil {
		return raw, nil
	}
	return e.normalize(raw)
}

func TestEngineRegistryRegistrationAndOrdering(t *testing.T) {
	registry, err := NewEngineRegistry(
		stubEngine{info: EngineInfo{ID: "zeta", Name: "Zeta"}},
		stubEngine{info: EngineInfo{ID: "alpha", Name: "Alpha"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	items := registry.Engines()
	if len(items) != 2 || items[0].ID != "alpha" || items[1].ID != "zeta" {
		t.Fatalf("unexpected engine order: %+v", items)
	}
	if err := registry.Register(stubEngine{info: EngineInfo{ID: "alpha", Name: "Another"}}); err == nil {
		t.Fatal("expected duplicate engine error")
	}
	if !registry.Has("alpha") || registry.Has("missing") {
		t.Fatal("unexpected registry lookup result")
	}
}

func TestEngineRegistryRejectsInvalidDefinitions(t *testing.T) {
	for _, test := range []struct {
		name   string
		engine Engine
	}{
		{name: "nil"},
		{name: "invalid id", engine: stubEngine{info: EngineInfo{ID: "Invalid", Name: "Invalid"}}},
		{name: "mismatched metadata", engine: stubEngine{info: EngineInfo{ID: "actual", Name: "Actual", Description: ""}, normalize: nil}},
		{name: "missing name", engine: stubEngine{info: EngineInfo{ID: "valid"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry, err := NewEngineRegistry()
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "mismatched metadata" {
				test.engine = mismatchedEngine{}
			}
			if err := registry.Register(test.engine); err == nil {
				t.Fatal("expected registration error")
			}
		})
	}
}

type mismatchedEngine struct{}

func (mismatchedEngine) ID() string { return "actual" }
func (mismatchedEngine) Info() EngineInfo {
	return EngineInfo{ID: "other", Name: "Mismatch"}
}
func (mismatchedEngine) NormalizeConfig(raw json.RawMessage) (json.RawMessage, error) {
	return raw, nil
}

func TestEngineRegistryNormalizesThroughExtension(t *testing.T) {
	registry, err := NewEngineRegistry(stubEngine{
		info: EngineInfo{ID: "custom", Name: "Custom"},
		normalize: func(raw json.RawMessage) (json.RawMessage, error) {
			var config struct {
				Value int `json:"value"`
			}
			if err := json.Unmarshal(raw, &config); err != nil {
				return nil, err
			}
			config.Value++
			return json.Marshal(config)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := registry.NormalizeConfig("custom", json.RawMessage(`{"value":2}`))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Value int `json:"value"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.Value != 3 {
		t.Fatalf("custom normalizer was not used: %+v", config)
	}
	if _, err := registry.NormalizeConfig("missing", json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected unknown engine error")
	} else {
		var validation *ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("unknown engine error = %v, want ValidationError", err)
		}
	}
}

func TestEngineRegistriesAreIndependent(t *testing.T) {
	first, err := NewEngineRegistry(stubEngine{info: EngineInfo{ID: "first", Name: "First"}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewEngineRegistry(stubEngine{info: EngineInfo{ID: "second", Name: "Second"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{first.Engines()[0].ID, second.Engines()[0].ID}; !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Fatalf("registries share state: %v", got)
	}
}

var _ enginecontract.Engine = stubEngine{}
