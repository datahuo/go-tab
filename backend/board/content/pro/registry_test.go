package pro

import (
	"testing"

	"github.com/go-tab/go-tab/backend/board"
	"github.com/go-tab/go-tab/backend/pro"
)

func TestPackagesArePrivateAndValid(t *testing.T) {
	packages, err := Packages()
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 1 {
		t.Fatalf("packages = %d", len(packages))
	}
	pkg := packages[0]
	if pkg.Manifest.ID != "pro-operations" || pkg.Manifest.RequiredPermission != pro.PermissionBoard {
		t.Fatalf("unexpected manifest: %+v", pkg.Manifest)
	}
	if len(pkg.Queries) != 1 || pkg.Queries[0].Name != board.QueryName(pkg.Manifest.ID, "readiness") {
		t.Fatalf("unexpected queries: %+v", pkg.Queries)
	}
	if _, err := board.NewRegistry(pkg); err != nil {
		t.Fatalf("invalid package: %v", err)
	}
}
