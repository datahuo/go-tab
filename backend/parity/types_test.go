package parity

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLoadBuiltinSuiteCoversFourSlices(t *testing.T) {
	suite, err := LoadSuite("../../schema/parity/v1/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, test := range suite.Cases {
		seen[test.Slice] = true
	}
	for _, slice := range []string{"auth", "datasource", "query", "mount"} {
		if !seen[slice] {
			t.Fatalf("missing slice %s", slice)
		}
	}
}

func TestValidateSuiteRejectsDuplicateAndUnknownOperation(t *testing.T) {
	suite := Suite{Version: SuiteVersion, Cases: []Case{
		{ID: "one", Slice: "auth", Operation: "login", Expect: Expectation{Outcome: "success"}},
		{ID: "one", Slice: "auth", Operation: "login", Expect: Expectation{Outcome: "success"}},
	}}
	if err := ValidateSuite(suite); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
	suite.Cases = suite.Cases[:1]
	suite.Cases[0].Operation = "unknown"
	if err := ValidateSuite(suite); err == nil || !strings.Contains(err.Error(), "操作无效") {
		t.Fatalf("expected operation error, got %v", err)
	}
}

func TestExpandCaseDoesNotMutateSuite(t *testing.T) {
	original := Case{ID: "one", Input: map[string]any{"nested": map[string]any{"value": "{{RUN_ID}}"}}, Expect: Expectation{Name: "{{RUN_ID}}"}}
	expanded := ExpandCase(original, Variables{"RUN_ID": "abc"})
	if expanded.Input["nested"].(map[string]any)["value"] != "abc" || expanded.Expect.Name != "abc" {
		t.Fatalf("expanded case = %#v", expanded)
	}
	if original.Input["nested"].(map[string]any)["value"] != "{{RUN_ID}}" {
		t.Fatal("suite case was mutated")
	}
}

func TestMatchExpectationDetectsSecurityAndRowDifferences(t *testing.T) {
	expect := Expectation{Outcome: "success", CredentialLeak: boolPtr(false), Rows: []map[string]any{{"answer": float64(7)}}}
	observation := Observation{Outcome: "success", CredentialLeak: true, Rows: []map[string]any{{"answer": float64(8)}}}
	differences := MatchExpectation(expect, observation)
	if len(differences) != 2 {
		t.Fatalf("differences = %v", differences)
	}
}

func TestCompareObservationsIgnoresOutputs(t *testing.T) {
	left := Observation{Outcome: "success", Outputs: map[string]string{"token": "left"}}
	right := Observation{Outcome: "success", Outputs: map[string]string{"token": "right"}}
	if differences := CompareObservations(left, right); len(differences) != 0 {
		t.Fatalf("unexpected differences: %v", differences)
	}
	right.CredentialLeak = true
	if differences := CompareObservations(left, right); len(differences) != 1 {
		t.Fatalf("security difference not detected: %v", differences)
	}
}

func TestReportDoesNotSerializeOutputs(t *testing.T) {
	report := Report{Cases: []CaseResult{{ID: "login", Observations: map[string]Observation{TargetGoTab: {Outputs: map[string]string{"token": "secret-token"}}}}}}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-token") {
		t.Fatalf("report leaked output: %s", raw)
	}
}
