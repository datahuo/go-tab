package mysql

import (
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
)

func TestBuildDSNFromStructuredConnection(t *testing.T) {
	dsn, err := (Driver{}).BuildDSN(drivercontract.Connection{
		Host: "127.0.0.1", Port: 3307, Database: "go_tab_test", Username: "go_tab", Password: "test-secret",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if config.Addr != "127.0.0.1:3307" || config.DBName != "go_tab_test" || config.User != "go_tab" || config.Passwd != "test-secret" {
		t.Fatalf("unexpected connection config: %+v", config)
	}
	if !config.ParseTime || config.MultiStatements || config.Timeout <= 0 || config.ReadTimeout <= 0 || config.WriteTimeout <= 0 {
		t.Fatalf("unsafe or incomplete MySQL defaults: %+v", config)
	}
	if err := (Driver{}).ValidateDSN(dsn); err != nil {
		t.Fatal(err)
	}
}

func TestBuildDSNPreservesOmittedFieldsOnEdit(t *testing.T) {
	previous, err := (Driver{}).BuildDSN(drivercontract.Connection{
		Host: "db.internal", Port: 3306, Database: "go_tab_test", Username: "go_tab", Password: "keep-me",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := (Driver{}).BuildDSN(drivercontract.Connection{Password: "replace-me"}, previous)
	if err != nil {
		t.Fatal(err)
	}
	config, err := mysql.ParseDSN(updated)
	if err != nil {
		t.Fatal(err)
	}
	if config.Addr != "db.internal:3306" || config.DBName != "go_tab_test" || config.User != "go_tab" || config.Passwd != "replace-me" {
		t.Fatalf("edit did not preserve omitted fields: %+v", config)
	}
	preserved, err := (Driver{}).BuildDSN(drivercontract.Connection{}, previous)
	if err != nil {
		t.Fatal(err)
	}
	config, err = mysql.ParseDSN(preserved)
	if err != nil || config.Passwd != "keep-me" {
		t.Fatalf("empty password should preserve original: config=%+v err=%v", config, err)
	}
}

func TestBuildDSNRejectsMissingCredentialsAndInvalidPorts(t *testing.T) {
	for _, connection := range []drivercontract.Connection{
		{Host: "localhost", Database: "go_tab_test", Username: "go_tab"},
		{Host: "localhost", Port: 0, Username: "go_tab", Password: "x"},
		{Port: 3306, Database: "go_tab_test", Username: "go_tab", Password: "x"},
		{Host: "localhost", Port: 65536, Database: "go_tab_test", Username: "go_tab", Password: "x"},
	} {
		if _, err := (Driver{}).BuildDSN(connection, ""); err == nil {
			t.Fatalf("expected invalid connection: %+v", connection)
		}
	}
}

func TestValidateDSNRejectsMultipleStatementsWithoutLeakingCredentials(t *testing.T) {
	config := mysql.NewConfig()
	config.User = "go_tab"
	config.Passwd = "do-not-leak"
	config.Net = "tcp"
	config.Addr = "127.0.0.1:3306"
	config.DBName = "go_tab_test"
	config.MultiStatements = true
	err := (Driver{}).ValidateDSN(config.FormatDSN())
	if err == nil || !strings.Contains(err.Error(), "多语句") {
		t.Fatalf("expected multi-statement rejection, got %v", err)
	}
	if strings.Contains(err.Error(), "do-not-leak") {
		t.Fatal("validation error leaked credentials")
	}
}
