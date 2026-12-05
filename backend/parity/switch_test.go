package parity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSwitchStoreDefaultsAndRollback(t *testing.T) {
	store := SwitchStore{Path: filepath.Join(t.TempDir(), "nested", "switch.json")}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, slice := range validSlices {
		if state.Slices[slice].Target != TargetLegacy {
			t.Fatalf("slice %s did not default to legacy", slice)
		}
	}

	state, err = store.Switch("query", TargetGoTab, "shadow acceptance")
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != 1 || state.Slices["query"].Target != TargetGoTab || state.Slices["query"].Previous != TargetLegacy {
		t.Fatalf("unexpected switch state: %#v", state)
	}
	info, err := os.Stat(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state mode = %o, want 0600", info.Mode().Perm())
	}

	state, err = store.Rollback("query", "rollback verification")
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != 2 || state.Slices["query"].Target != TargetLegacy || state.Slices["query"].Previous != TargetGoTab {
		t.Fatalf("unexpected rollback state: %#v", state)
	}
	if _, err := store.Switch("unknown", TargetGoTab, ""); err == nil {
		t.Fatal("expected unknown slice error")
	}
	if _, err := store.Switch("query", "unknown", ""); err == nil {
		t.Fatal("expected unknown target error")
	}
}

func TestSwitchStoreFailsClosedOnCorruptState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "switch.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := SwitchStore{Path: path}
	if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), "拒绝启动") {
		t.Fatalf("expected fail-closed error, got %v", err)
	}
	if _, err := store.Switch("auth", TargetGoTab, ""); err == nil {
		t.Fatal("corrupt state must not be overwritten")
	}
}

func TestSwitchStoreSerializesConcurrentWriters(t *testing.T) {
	store := SwitchStore{Path: filepath.Join(t.TempDir(), "switch.json")}
	var wait sync.WaitGroup
	errors := make(chan error, len(validSlices))
	for _, slice := range validSlices {
		slice := slice
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := store.Switch(slice, TargetGoTab, fmt.Sprintf("switch %s", slice))
			errors <- err
		}()
	}
	wait.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.Generation != uint64(len(validSlices)) {
		t.Fatalf("generation = %d, want %d", state.Generation, len(validSlices))
	}
	for _, slice := range validSlices {
		if state.Slices[slice].Target != TargetGoTab {
			t.Fatalf("slice %s lost concurrent update", slice)
		}
	}
}
