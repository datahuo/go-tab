package pro

import (
	"strings"
	"testing"
	"time"
)

func TestLoadAtEntitlementBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	valid := `{"product":"go-tab-pro","features":["pro.saved_views","pro.boards"],"expires_at":"2026-11-30T12:00:00Z"}`
	entitlement, err := LoadAt(valid, now)
	if err != nil {
		t.Fatal(err)
	}
	if !entitlement.Enabled() || !entitlement.Allows(FeatureSavedViews) || entitlement.Allows("unknown") {
		t.Fatalf("unexpected entitlement: %+v", entitlement)
	}
	if err := entitlement.Require(FeatureSavedViews, FeatureBoards); err != nil {
		t.Fatal(err)
	}
	if err := entitlement.Require("unknown"); err == nil {
		t.Fatal("missing feature was accepted")
	}
	if empty, err := LoadAt("  ", now); err != nil || empty.Enabled() {
		t.Fatalf("empty entitlement = %+v, %v", empty, err)
	}
	if err := (Entitlement{}).Require(FeatureSavedViews); err == nil {
		t.Fatal("zero entitlement was accepted")
	}

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"damaged", `{`, "损坏"},
		{"wrong product", `{"product":"other","features":["pro.saved_views"],"expires_at":"2026-11-30T12:00:00Z"}`, "产品无效"},
		{"empty features", `{"product":"go-tab-pro","features":[],"expires_at":"2026-11-30T12:00:00Z"}`, "功能清单为空"},
		{"missing expiry", `{"product":"go-tab-pro","features":["pro.saved_views"]}`, "已过期"},
		{"expired", `{"product":"go-tab-pro","features":["pro.saved_views"],"expires_at":"2026-11-29T12:00:00Z"}`, "已过期"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := LoadAt(test.raw, now); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %s", err, test.want)
			}
		})
	}
}
