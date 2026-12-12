package scheduler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestPriorityInflationShowsEarlierTrainingAccess(t *testing.T) {
	scenario, err := PriorityInflationScenario(Controls{
		ProjectASharePercent:  50,
		MinimumRuntimeMinutes: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	comparison, err := Compare(scenario)
	if err != nil {
		t.Fatal(err)
	}

	priorityStart := jobOutcome(t, comparison.PriorityFirst, "boreal-train").FirstStartMinute
	fairStart := jobOutcome(t, comparison.BudgetFairShare, "boreal-train").FirstStartMinute
	if priorityStart != 16 {
		t.Fatalf("priority-first Boreal training start = %d, want 16", priorityStart)
	}
	if fairStart != 2 {
		t.Fatalf("fair-share Boreal training start = %d, want 2", fairStart)
	}
	if comparison.PriorityFirst.Metrics.Preemptions != 0 {
		t.Fatalf("priority-first preemptions = %d, want 0", comparison.PriorityFirst.Metrics.Preemptions)
	}
	if comparison.BudgetFairShare.Metrics.Preemptions == 0 {
		t.Fatal("fair-share should preempt at least one resumable job")
	}
}

func TestSimulationDeterministicAndRespectsInvariants(t *testing.T) {
	scenario, err := PriorityInflationScenario(Controls{
		ProjectASharePercent:  50,
		MinimumRuntimeMinutes: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, policy := range []Policy{PolicyPriorityFirst, PolicyBudgetFairShare} {
		first, err := Simulate(scenario, policy)
		if err != nil {
			t.Fatal(err)
		}
		second, err := Simulate(scenario, policy)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("%s results differ between identical runs", policy)
		}
		assertSimulationInvariants(t, scenario, first)
	}
}

func TestFairShareRespectsProtectedRuntime(t *testing.T) {
	scenario, err := PriorityInflationScenario(Controls{
		ProjectASharePercent:  50,
		MinimumRuntimeMinutes: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := Simulate(scenario, PolicyBudgetFairShare)
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range result.Segments {
		if segment.EndReason == "preempted" && segment.EndMinute-segment.StartMinute < scenario.MinimumRuntimeMinutes {
			t.Errorf("job %s was preempted after %d min, before its %d-min protection elapsed",
				segment.JobID, segment.EndMinute-segment.StartMinute, scenario.MinimumRuntimeMinutes)
		}
	}
}

func TestNonResumableJobIsNeverPreempted(t *testing.T) {
	scenario, err := PriorityInflationScenario(Controls{
		ProjectASharePercent:  50,
		MinimumRuntimeMinutes: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	scenario.Jobs[0].Resumable = false
	result, err := Simulate(scenario, PolicyBudgetFairShare)
	if err != nil {
		t.Fatal(err)
	}
	for _, segment := range result.Segments {
		if segment.JobID == scenario.Jobs[0].ID && segment.EndReason == "preempted" {
			t.Fatalf("non-resumable job %s was preempted", segment.JobID)
		}
	}
}

func TestValidateRejectsInvalidScenario(t *testing.T) {
	scenario, err := PriorityInflationScenario(Controls{ProjectASharePercent: 50, MinimumRuntimeMinutes: 2})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		change func(*Scenario)
	}{
		{"budget shares do not sum to one", func(s *Scenario) { s.Projects[0].BudgetShare = 0.4 }},
		{"unknown project", func(s *Scenario) { s.Jobs[0].ProjectID = "missing" }},
		{"demand exceeds capacity", func(s *Scenario) { s.Jobs[0].GPUs = s.CapacityGPUs + 1 }},
		{"duplicate job id", func(s *Scenario) { s.Jobs[1].ID = s.Jobs[0].ID }},
		{"negative arrival", func(s *Scenario) { s.Jobs[0].ArrivalMinute = -1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			copy := cloneScenario(scenario)
			test.change(&copy)
			if err := Validate(copy); err == nil {
				t.Fatal("Validate returned nil for invalid scenario")
			}
		})
	}
}

func TestPriorityInflationControlsBounds(t *testing.T) {
	for _, controls := range []Controls{
		{ProjectASharePercent: 9, MinimumRuntimeMinutes: 2},
		{ProjectASharePercent: 91, MinimumRuntimeMinutes: 2},
		{ProjectASharePercent: 50, MinimumRuntimeMinutes: 0},
		{ProjectASharePercent: 50, MinimumRuntimeMinutes: 11},
	} {
		if _, err := PriorityInflationScenario(controls); err == nil {
			t.Errorf("PriorityInflationScenario(%+v) returned nil error", controls)
		}
	}
}

func TestSimulateHandler(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/scheduler/simulate",
		strings.NewReader(`{"project_a_share_percent":50,"minimum_runtime_minutes":2}`))
	response := httptest.NewRecorder()
	SimulateHandler(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var comparison Comparison
	if err := json.NewDecoder(response.Body).Decode(&comparison); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if comparison.BudgetFairShare.Metrics.Preemptions == 0 {
		t.Fatal("response omitted fair-share preemptions")
	}
}

func TestSimulateHandlerRejectsInvalidInput(t *testing.T) {
	for _, body := range []string{
		`{"project_a_share_percent":0,"minimum_runtime_minutes":2}`,
		`{"project_a_share_percent":50,"minimum_runtime_minutes":2,"extra":true}`,
		`{"project_a_share_percent":50,"minimum_runtime_minutes":2} {}`,
	} {
		request := httptest.NewRequest(http.MethodPost, "/scheduler/simulate", strings.NewReader(body))
		response := httptest.NewRecorder()
		SimulateHandler(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", body, response.Code)
		}
	}
}

func assertSimulationInvariants(t *testing.T, scenario Scenario, result Simulation) {
	t.Helper()
	jobByID := make(map[string]Job, len(scenario.Jobs))
	for _, job := range scenario.Jobs {
		jobByID[job.ID] = job
	}
	minuteUsage := make([]int, result.Metrics.MakespanMinutes)
	executed := make(map[string]int, len(scenario.Jobs))
	firstStart := make(map[string]int, len(scenario.Jobs))
	lastEnd := make(map[string]int, len(scenario.Jobs))
	preemptions := make(map[string]int, len(scenario.Jobs))
	for _, segment := range result.Segments {
		job, ok := jobByID[segment.JobID]
		if !ok {
			t.Fatalf("segment refers to unknown job %q", segment.JobID)
		}
		if segment.StartMinute < job.ArrivalMinute || segment.EndMinute <= segment.StartMinute {
			t.Errorf("invalid segment for %s: %+v", segment.JobID, segment)
		}
		if segment.GPUs != job.GPUs {
			t.Errorf("segment for %s uses %d GPUs, want %d", segment.JobID, segment.GPUs, job.GPUs)
		}
		executed[segment.JobID] += segment.EndMinute - segment.StartMinute
		if _, ok := firstStart[segment.JobID]; !ok || segment.StartMinute < firstStart[segment.JobID] {
			firstStart[segment.JobID] = segment.StartMinute
		}
		if segment.EndMinute > lastEnd[segment.JobID] {
			lastEnd[segment.JobID] = segment.EndMinute
		}
		if segment.EndReason == "preempted" {
			preemptions[segment.JobID]++
			if segment.EndMinute-segment.StartMinute < scenario.MinimumRuntimeMinutes {
				t.Errorf("preempted segment for %s ran less than protected runtime", segment.JobID)
			}
		}
		for minute := segment.StartMinute; minute < segment.EndMinute; minute++ {
			minuteUsage[minute] += segment.GPUs
		}
	}
	for minute, used := range minuteUsage {
		if used > scenario.CapacityGPUs {
			t.Errorf("minute %d uses %d GPUs, capacity is %d", minute, used, scenario.CapacityGPUs)
		}
	}
	if len(result.Jobs) != len(scenario.Jobs) {
		t.Fatalf("got %d job outcomes, want %d", len(result.Jobs), len(scenario.Jobs))
	}
	for _, outcome := range result.Jobs {
		job := jobByID[outcome.JobID]
		if executed[job.ID] != job.DurationMinutes {
			t.Errorf("job %s ran %d min, want %d", job.ID, executed[job.ID], job.DurationMinutes)
		}
		if firstStart[job.ID] != outcome.FirstStartMinute {
			t.Errorf("job %s first start = %d, outcome says %d", job.ID, firstStart[job.ID], outcome.FirstStartMinute)
		}
		if lastEnd[job.ID] != outcome.CompletionMinute {
			t.Errorf("job %s completion = %d, outcome says %d", job.ID, lastEnd[job.ID], outcome.CompletionMinute)
		}
		if outcome.QueueWaitMinutes != outcome.CompletionMinute-job.ArrivalMinute-job.DurationMinutes {
			t.Errorf("job %s queue wait = %d, lifecycle implies %d", job.ID, outcome.QueueWaitMinutes,
				outcome.CompletionMinute-job.ArrivalMinute-job.DurationMinutes)
		}
		if preemptions[job.ID] != outcome.Preemptions {
			t.Errorf("job %s preemptions = %d segments, outcome says %d", job.ID, preemptions[job.ID], outcome.Preemptions)
		}
	}
}

func jobOutcome(t *testing.T, simulation Simulation, id string) JobOutcome {
	t.Helper()
	for _, outcome := range simulation.Jobs {
		if outcome.JobID == id {
			return outcome
		}
	}
	t.Fatalf("job outcome %q not found", id)
	return JobOutcome{}
}

func cloneScenario(s Scenario) Scenario {
	copy := s
	copy.Projects = append([]Project(nil), s.Projects...)
	copy.Jobs = append([]Job(nil), s.Jobs...)
	return copy
}
