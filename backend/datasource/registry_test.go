package datasource_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

type stubDriver struct {
	info drivercontract.DriverInfo
	open func(context.Context, string) (*sql.DB, error)
}

func (d stubDriver) ID() string                      { return d.info.ID }
func (d stubDriver) Info() drivercontract.DriverInfo { return d.info }
func (d stubDriver) ValidateDSN(string) error        { return nil }
func (d stubDriver) Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if d.open != nil {
		return d.open(ctx, dsn)
	}
	return nil, errors.New("sensitive-driver-error")
}

func TestDriverRegistryRegistrationOrderingAndIsolation(t *testing.T) {
	registry, err := datasource.NewDriverRegistry(
		stubDriver{info: drivercontract.DriverInfo{ID: "zeta", Name: "Zeta"}},
		stubDriver{info: drivercontract.DriverInfo{ID: "alpha", Name: "Alpha"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	items := registry.Drivers()
	if len(items) != 2 || items[0].ID != "alpha" || items[1].ID != "zeta" {
		t.Fatalf("unexpected driver order: %+v", items)
	}
	if err := registry.Register(stubDriver{info: drivercontract.DriverInfo{ID: "alpha", Name: "Again"}}); err == nil {
		t.Fatal("expected duplicate registration error")
	}
	if !registry.Has("alpha") || registry.Has("missing") {
		t.Fatal("unexpected registry lookup")
	}
	other, err := datasource.NewDriverRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if other.Has("alpha") || len(other.Drivers()) != 0 {
		t.Fatal("registry instances share state")
	}
}

func TestDriverRegistryRejectsInvalidDefinitions(t *testing.T) {
	for _, test := range []struct {
		name   string
		driver datasource.Driver
	}{
		{name: "nil"},
		{name: "invalid id", driver: stubDriver{info: drivercontract.DriverInfo{ID: "Invalid", Name: "Invalid"}}},
		{name: "missing name", driver: stubDriver{info: drivercontract.DriverInfo{ID: "valid"}}},
		{name: "mismatched metadata", driver: mismatchedDriver{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry, err := datasource.NewDriverRegistry()
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Register(test.driver); err == nil {
				t.Fatal("expected registration error")
			}
		})
	}
}

type mismatchedDriver struct{}

func (mismatchedDriver) ID() string { return "actual" }
func (mismatchedDriver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{ID: "other", Name: "Mismatch"}
}
func (mismatchedDriver) ValidateDSN(string) error { return nil }
func (mismatchedDriver) Open(context.Context, string) (*sql.DB, error) {
	return nil, errors.New("unused")
}

func TestDriverRegistrySanitizesConnectionErrors(t *testing.T) {
	secret := "postgres://user:do-not-leak@localhost/db"
	registry, err := datasource.NewDriverRegistry(stubDriver{
		info: drivercontract.DriverInfo{ID: "custom", Name: "Custom"},
		open: func(context.Context, string) (*sql.DB, error) {
			return nil, errors.New(secret)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = registry.Open(context.Background(), "custom", secret)
	if !errors.Is(err, datasource.ErrConnectionFailed) || strings.Contains(err.Error(), secret) {
		t.Fatalf("Open error leaked connection details: %v", err)
	}
}
