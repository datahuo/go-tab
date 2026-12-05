package parity

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Target 是一个独立产品进程的契约适配器。
type Target interface {
	Name() string
	Execute(context.Context, Case, Variables) (Observation, error)
}

// CaseResult 保存单个用例在所有目标上的结果，不包含 token 或其他秘密。
type CaseResult struct {
	ID                 string                 `json:"id"`
	Slice              string                 `json:"slice"`
	Operation          string                 `json:"operation"`
	Observations       map[string]Observation `json:"observations"`
	Differences        []string               `json:"differences,omitempty"`
	DeclaredDivergence bool                   `json:"declared_divergence,omitempty"`
	Passed             bool                   `json:"passed"`
}

// Report 是影子执行的可审计结果。
type Report struct {
	Version    string       `json:"version"`
	StartedAt  time.Time    `json:"started_at"`
	FinishedAt time.Time    `json:"finished_at"`
	Passed     bool         `json:"passed"`
	Cases      []CaseResult `json:"cases"`
}

// Runner 按夹具顺序对多个目标执行同一组脱敏案例。
type Runner struct {
	Targets []Target
	Shared  Variables
	Now     func() time.Time
}

// Run 执行影子对照。任一目标错误或预期不符都会使报告失败；未声明的目标间差异同样失败。
func (r Runner) Run(ctx context.Context, suite Suite) (Report, error) {
	if err := ValidateSuite(suite); err != nil {
		return Report{}, err
	}
	if len(r.Targets) == 0 {
		return Report{}, fmt.Errorf("至少需要一个目标适配器")
	}
	now := r.Now
	if now == nil {
		now = time.Now
	}
	report := Report{Version: SuiteVersion, StartedAt: now().UTC(), Passed: true}
	outputs := make(map[string]Variables, len(r.Targets))
	for _, target := range r.Targets {
		if target == nil {
			return Report{}, fmt.Errorf("目标适配器不能为空")
		}
		if strings.TrimSpace(target.Name()) == "" {
			return Report{}, fmt.Errorf("目标适配器名称不能为空")
		}
		if _, exists := outputs[target.Name()]; exists {
			return Report{}, fmt.Errorf("目标适配器名称重复：%s", target.Name())
		}
		outputs[target.Name()] = cloneVariables(r.Shared)
	}

	for _, test := range suite.Cases {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		result := CaseResult{ID: test.ID, Slice: test.Slice, Operation: test.Operation, Observations: make(map[string]Observation), DeclaredDivergence: test.LegacyExpect != nil, Passed: true}
		for _, target := range r.Targets {
			variables := cloneVariables(outputs[target.Name()])
			expanded := ExpandCase(test, variables)
			observation, err := target.Execute(ctx, expanded, variables)
			if err != nil {
				result.Passed = false
				result.Differences = append(result.Differences, fmt.Sprintf("%s: %v", target.Name(), err))
				continue
			}
			result.Observations[target.Name()] = observation
			for key, value := range observation.Outputs {
				outputs[target.Name()][test.ID+"."+key] = value
			}
			expected := expanded.Expect
			if target.Name() == TargetLegacy && expanded.LegacyExpect != nil {
				expected = *expanded.LegacyExpect
			}
			for _, difference := range MatchExpectation(expected, observation) {
				result.Passed = false
				result.Differences = append(result.Differences, fmt.Sprintf("%s: %s", target.Name(), difference))
			}
		}
		if len(result.Observations) == len(r.Targets) && !result.DeclaredDivergence {
			for i := 1; i < len(r.Targets); i++ {
				left := result.Observations[r.Targets[0].Name()]
				right := result.Observations[r.Targets[i].Name()]
				for _, difference := range CompareObservations(left, right) {
					result.Passed = false
					result.Differences = append(result.Differences, fmt.Sprintf("%s/%s: %s", r.Targets[0].Name(), r.Targets[i].Name(), difference))
				}
			}
		}
		sort.Strings(result.Differences)
		if !result.Passed {
			report.Passed = false
		}
		report.Cases = append(report.Cases, result)
	}
	report.FinishedAt = now().UTC()
	return report, nil
}

func cloneVariables(variables Variables) Variables {
	result := make(Variables, len(variables))
	for key, value := range variables {
		result[key] = value
	}
	return result
}
