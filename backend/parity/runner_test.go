package parity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeTarget struct {
	name         string
	observations map[string]Observation
	errors       map[string]error
}

func (f fakeTarget) Name() string { return f.name }

func (f fakeTarget) Execute(_ context.Context, test Case, _ Variables) (Observation, error) {
	if err := f.errors[test.ID]; err != nil {
		return Observation{}, err
	}
	return f.observations[test.ID], nil
}

func TestRunnerPassesMatchingTargetsAndPropagatesOutputs(t *testing.T) {
	suite := Suite{Version: SuiteVersion, Cases: []Case{
		{ID: "login", Slice: "auth", Operation: "login", Expect: Expectation{Outcome: "success"}},
		{ID: "me", Slice: "auth", Operation: "me", Input: map[string]any{"token": "{{login.token}}"}, Expect: Expectation{Outcome: "success"}},
	}}
	left := fakeTarget{name: TargetGoTab, observations: map[string]Observation{
		"login": {Outcome: "success", Outputs: map[string]string{"token": "left-token"}},
		"me":    {Outcome: "success"},
	}}
	right := fakeTarget{name: TargetLegacy, observations: map[string]Observation{
		"login": {Outcome: "success", Outputs: map[string]string{"token": "right-token"}},
		"me":    {Outcome: "success"},
	}}
	report, err := (Runner{Targets: []Target{left, right}, Now: func() time.Time { return time.Unix(1, 0) }}).Run(context.Background(), suite)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed || len(report.Cases) != 2 {
		t.Fatalf("report = %#v", report)
	}
	raw, _ := json.Marshal(report)
	if strings.Contains(string(raw), "left-token") || strings.Contains(string(raw), "right-token") {
		t.Fatalf("report leaked tokens: %s", raw)
	}
}

func TestRunnerAllowsExplicitLegacyDivergence(t *testing.T) {
	legacyExpect := Expectation{Outcome: "success"}
	suite := Suite{Version: SuiteVersion, Cases: []Case{{
		ID: "write", Slice: "query", Operation: "execute",
		Expect: Expectation{Outcome: "query_rejected"}, LegacyExpect: &legacyExpect,
	}}}
	left := fakeTarget{name: TargetGoTab, observations: map[string]Observation{"write": {Outcome: "query_rejected"}}}
	right := fakeTarget{name: TargetLegacy, observations: map[string]Observation{"write": {Outcome: "success"}}}
	report, err := (Runner{Targets: []Target{left, right}}).Run(context.Background(), suite)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed || !report.Cases[0].DeclaredDivergence || len(report.Cases[0].Differences) != 0 {
		t.Fatalf("declared divergence not preserved: %#v", report)
	}
}

func TestRunnerFailsOnTargetDifferenceAndExecutionError(t *testing.T) {
	suite := Suite{Version: SuiteVersion, Cases: []Case{{ID: "one", Slice: "auth", Operation: "login", Expect: Expectation{Outcome: "success"}}}}
	left := fakeTarget{name: TargetGoTab, observations: map[string]Observation{"one": {Outcome: "success"}}}
	right := fakeTarget{name: TargetLegacy, observations: map[string]Observation{"one": {Outcome: "invalid_credentials"}}}
	report, err := (Runner{Targets: []Target{left, right}}).Run(context.Background(), suite)
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed || len(report.Cases[0].Differences) == 0 {
		t.Fatalf("difference not reported: %#v", report)
	}

	right = fakeTarget{name: TargetLegacy, errors: map[string]error{"one": errors.New("network unavailable")}}
	report, err = (Runner{Targets: []Target{left, right}}).Run(context.Background(), suite)
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed || !strings.Contains(strings.Join(report.Cases[0].Differences, " "), "network unavailable") {
		t.Fatalf("execution error not reported: %#v", report)
	}
}
