package scheduler

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type Project struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	BudgetShare float64 `json:"budget_share"`
}

type Job struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	ArrivalMinute   int    `json:"arrival_minute"`
	DurationMinutes int    `json:"duration_minutes"`
	GPUs            int    `json:"gpus"`
	Priority        int    `json:"priority"`
	Resumable       bool   `json:"resumable"`
}

type Scenario struct {
	Name                  string    `json:"name"`
	CapacityGPUs          int       `json:"capacity_gpus"`
	LookbackMinutes       int       `json:"lookback_minutes"`
	MinimumRuntimeMinutes int       `json:"minimum_runtime_minutes"`
	Projects              []Project `json:"projects"`
	Jobs                  []Job     `json:"jobs"`
}

type Policy string

const (
	PolicyPriorityFirst   Policy = "priority_first"
	PolicyBudgetFairShare Policy = "budget_fair_share"
)

type Segment struct {
	JobID       string `json:"job_id"`
	ProjectID   string `json:"project_id"`
	StartMinute int    `json:"start_minute"`
	EndMinute   int    `json:"end_minute"`
	GPUs        int    `json:"gpus"`
	EndReason   string `json:"end_reason"`
}

type Event struct {
	TimeMinute int    `json:"time_minute"`
	Type       string `json:"type"`
	JobID      string `json:"job_id"`
	ProjectID  string `json:"project_id"`
	Reason     string `json:"reason,omitempty"`
}

type JobOutcome struct {
	JobID            string `json:"job_id"`
	ProjectID        string `json:"project_id"`
	FirstStartMinute int    `json:"first_start_minute"`
	CompletionMinute int    `json:"completion_minute"`
	QueueWaitMinutes int    `json:"queue_wait_minutes"`
	Preemptions      int    `json:"preemptions"`
}

type ProjectUsage struct {
	ProjectID            string  `json:"project_id"`
	ProjectName          string  `json:"project_name"`
	BudgetShare          float64 `json:"budget_share"`
	GPUMinutes           int     `json:"gpu_minutes"`
	WorkloadSharePercent float64 `json:"workload_share_percent"`
	FirstAccessMinute    int     `json:"first_access_minute"`
}

type Metrics struct {
	CompletedJobs        int            `json:"completed_jobs"`
	MakespanMinutes      int            `json:"makespan_minutes"`
	MeanQueueWaitMinutes float64        `json:"mean_queue_wait_minutes"`
	P95QueueWaitMinutes  int            `json:"p95_queue_wait_minutes"`
	MaxQueueWaitMinutes  int            `json:"max_queue_wait_minutes"`
	Preemptions          int            `json:"preemptions"`
	UtilizationPercent   float64        `json:"utilization_percent"`
	TotalGPUMinutes      int            `json:"total_gpu_minutes"`
	ProjectUsage         []ProjectUsage `json:"project_usage"`
}

type Simulation struct {
	Policy   Policy       `json:"policy"`
	Metrics  Metrics      `json:"metrics"`
	Segments []Segment    `json:"segments"`
	Events   []Event      `json:"events"`
	Jobs     []JobOutcome `json:"jobs"`
}

type Comparison struct {
	Scenario        Scenario   `json:"scenario"`
	PriorityFirst   Simulation `json:"priority_first"`
	BudgetFairShare Simulation `json:"budget_fair_share"`
}

type Controls struct {
	ProjectASharePercent  int `json:"project_a_share_percent"`
	MinimumRuntimeMinutes int `json:"minimum_runtime_minutes"`
}

func PriorityInflationScenario(controls Controls) (Scenario, error) {
	if controls.ProjectASharePercent < 10 || controls.ProjectASharePercent > 90 {
		return Scenario{}, errors.New("project_a_share_percent must be between 10 and 90")
	}
	if controls.MinimumRuntimeMinutes < 1 || controls.MinimumRuntimeMinutes > 10 {
		return Scenario{}, errors.New("minimum_runtime_minutes must be between 1 and 10")
	}

	shareA := float64(controls.ProjectASharePercent) / 100
	return Scenario{
		Name:                  "Priority inflation",
		CapacityGPUs:          4,
		LookbackMinutes:       12,
		MinimumRuntimeMinutes: controls.MinimumRuntimeMinutes,
		Projects: []Project{
			{ID: "aster", Name: "Aster", BudgetShare: shareA},
			{ID: "boreal", Name: "Boreal", BudgetShare: 1 - shareA},
		},
		Jobs: []Job{
			{ID: "aster-train", ProjectID: "aster", ArrivalMinute: 0, DurationMinutes: 16, GPUs: 3, Priority: 100, Resumable: true},
			{ID: "aster-debug", ProjectID: "aster", ArrivalMinute: 0, DurationMinutes: 6, GPUs: 1, Priority: 100, Resumable: true},
			{ID: "boreal-train", ProjectID: "boreal", ArrivalMinute: 1, DurationMinutes: 12, GPUs: 3, Priority: 100, Resumable: true},
			{ID: "boreal-debug", ProjectID: "boreal", ArrivalMinute: 2, DurationMinutes: 5, GPUs: 1, Priority: 100, Resumable: true},
		},
	}, nil
}

func Compare(s Scenario) (Comparison, error) {
	priority, err := Simulate(s, PolicyPriorityFirst)
	if err != nil {
		return Comparison{}, err
	}
	fairShare, err := Simulate(s, PolicyBudgetFairShare)
	if err != nil {
		return Comparison{}, err
	}
	return Comparison{Scenario: s, PriorityFirst: priority, BudgetFairShare: fairShare}, nil
}

func Validate(s Scenario) error {
	if s.CapacityGPUs < 1 || s.CapacityGPUs > 256 {
		return errors.New("capacity_gpus must be between 1 and 256")
	}
	if s.LookbackMinutes < 1 || s.LookbackMinutes > 100_000 {
		return errors.New("lookback_minutes must be between 1 and 100000")
	}
	if s.MinimumRuntimeMinutes < 1 || s.MinimumRuntimeMinutes > 10_000 {
		return errors.New("minimum_runtime_minutes must be between 1 and 10000")
	}
	if len(s.Projects) < 2 || len(s.Projects) > 100 {
		return errors.New("projects must contain between 2 and 100 entries")
	}
	if len(s.Jobs) == 0 || len(s.Jobs) > 10_000 {
		return errors.New("jobs must contain between 1 and 10000 entries")
	}

	projects := make(map[string]Project, len(s.Projects))
	totalShare := 0.0
	for _, project := range s.Projects {
		if project.ID == "" || project.Name == "" {
			return errors.New("project id and name are required")
		}
		if _, exists := projects[project.ID]; exists {
			return fmt.Errorf("duplicate project id %q", project.ID)
		}
		if project.BudgetShare <= 0 || project.BudgetShare > 1 {
			return fmt.Errorf("project %q budget_share must be greater than 0 and at most 1", project.ID)
		}
		projects[project.ID] = project
		totalShare += project.BudgetShare
	}
	if math.Abs(totalShare-1) > 1e-9 {
		return errors.New("project budget shares must add up to 1")
	}

	ids := make(map[string]struct{}, len(s.Jobs))
	totalRuntime := 0
	for _, job := range s.Jobs {
		if job.ID == "" || job.ProjectID == "" {
			return errors.New("job id and project_id are required")
		}
		if _, exists := ids[job.ID]; exists {
			return fmt.Errorf("duplicate job id %q", job.ID)
		}
		ids[job.ID] = struct{}{}
		if _, exists := projects[job.ProjectID]; !exists {
			return fmt.Errorf("job %q refers to unknown project %q", job.ID, job.ProjectID)
		}
		if job.ArrivalMinute < 0 {
			return fmt.Errorf("job %q arrival_minute cannot be negative", job.ID)
		}
		if job.DurationMinutes < 1 {
			return fmt.Errorf("job %q duration_minutes must be positive", job.ID)
		}
		if job.GPUs < 1 || job.GPUs > s.CapacityGPUs {
			return fmt.Errorf("job %q gpus must be between 1 and cluster capacity", job.ID)
		}
		totalRuntime += job.DurationMinutes
	}
	if totalRuntime > 1_000_000 {
		return errors.New("total job runtime exceeds simulation limit")
	}
	return nil
}

func Simulate(s Scenario, policy Policy) (Simulation, error) {
	if err := Validate(s); err != nil {
		return Simulation{}, err
	}
	if policy != PolicyPriorityFirst && policy != PolicyBudgetFairShare {
		return Simulation{}, fmt.Errorf("unknown policy %q", policy)
	}

	projectByID := make(map[string]Project, len(s.Projects))
	for _, project := range s.Projects {
		projectByID[project.ID] = project
	}
	states := make([]jobState, len(s.Jobs))
	for i, job := range s.Jobs {
		states[i] = jobState{job: job, remaining: job.DurationMinutes, waitingSince: job.ArrivalMinute}
	}

	running := make(map[int]bool)
	history := make([]minuteUsage, 0)
	segments := make([]Segment, 0, len(s.Jobs)*2)
	events := make([]Event, 0, len(s.Jobs)*3)
	completed := 0
	preemptions := 0
	makespan := 0

	for now := 0; completed < len(states); {
		if now > 1_000_000 {
			return Simulation{}, errors.New("simulation exceeded time limit")
		}

		if policy == PolicyPriorityFirst {
			schedulePriority(states, running, now, s.CapacityGPUs, &segments, &events)
		} else {
			scheduleFairShare(states, running, now, s, projectByID, history, &segments, &events, &preemptions)
		}

		active := 0
		for i, state := range states {
			if !running[i] {
				continue
			}
			active++
			state.remaining--
			history = append(history, minuteUsage{minute: now, projectID: state.job.ProjectID, gpus: state.job.GPUs})
			if state.remaining == 0 {
				closeSegment(&segments, state, now+1, "completed")
				running[i] = false
				state.completed = true
				state.completionMinute = now + 1
				completed++
				events = append(events, Event{TimeMinute: now + 1, Type: "completed", JobID: state.job.ID, ProjectID: state.job.ProjectID})
			}
			states[i] = state
		}

		if completed == len(states) {
			makespan = now + 1
			break
		}
		if active == 0 {
			next := nextArrival(states, now)
			if next < 0 {
				return Simulation{}, errors.New("simulation deadlocked before all jobs completed")
			}
			if next <= now {
				return Simulation{}, errors.New("simulation could not schedule a ready job")
			}
			now = next
			continue
		}
		makespan = now + 1
		now++
	}

	outcomes := make([]JobOutcome, len(states))
	for i, state := range states {
		outcomes[i] = JobOutcome{
			JobID:            state.job.ID,
			ProjectID:        state.job.ProjectID,
			FirstStartMinute: state.firstStartMinute,
			CompletionMinute: state.completionMinute,
			QueueWaitMinutes: state.waitingMinutes,
			Preemptions:      state.preemptions,
		}
	}
	sort.SliceStable(segments, func(i, j int) bool {
		if segments[i].StartMinute != segments[j].StartMinute {
			return segments[i].StartMinute < segments[j].StartMinute
		}
		if segments[i].ProjectID != segments[j].ProjectID {
			return segments[i].ProjectID < segments[j].ProjectID
		}
		return segments[i].JobID < segments[j].JobID
	})
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].TimeMinute != events[j].TimeMinute {
			return events[i].TimeMinute < events[j].TimeMinute
		}
		if events[i].Type != events[j].Type {
			return events[i].Type < events[j].Type
		}
		return events[i].JobID < events[j].JobID
	})
	metrics := calculateMetrics(s, projectByID, outcomes, segments, makespan, preemptions)
	return Simulation{Policy: policy, Metrics: metrics, Segments: segments, Events: events, Jobs: outcomes}, nil
}

type jobState struct {
	job              Job
	remaining        int
	waitingSince     int
	waitingMinutes   int
	firstStartMinute int
	completionMinute int
	segmentStart     int
	preemptions      int
	started          bool
	completed        bool
}

type minuteUsage struct {
	minute    int
	projectID string
	gpus      int
}

func schedulePriority(states []jobState, running map[int]bool, now, capacity int, segments *[]Segment, events *[]Event) {
	used := runningGPUs(states, running)
	candidates := make([]int, 0, len(states))
	for i, state := range states {
		if !running[i] && !state.completed && state.job.ArrivalMinute <= now {
			candidates = append(candidates, i)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := states[candidates[i]].job, states[candidates[j]].job
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if a.ArrivalMinute != b.ArrivalMinute {
			return a.ArrivalMinute < b.ArrivalMinute
		}
		return a.ID < b.ID
	})
	for _, i := range candidates {
		state := states[i]
		if used+state.job.GPUs > capacity {
			continue
		}
		startJob(&state, i, running, now, events)
		states[i] = state
		used += state.job.GPUs
	}
}

func scheduleFairShare(
	states []jobState,
	running map[int]bool,
	now int,
	scenario Scenario,
	projects map[string]Project,
	history []minuteUsage,
	segments *[]Segment,
	events *[]Event,
	preemptions *int,
) {
	selected := make(map[int]bool)
	projectedGPUMinutes := make(map[string]float64)
	used := 0

	for i, state := range states {
		if !running[i] {
			continue
		}
		elapsed := now - state.segmentStart
		if !state.job.Resumable || elapsed < scenario.MinimumRuntimeMinutes {
			selected[i] = true
			used += state.job.GPUs
			protectedRemaining := scenario.MinimumRuntimeMinutes - elapsed
			if protectedRemaining > 0 {
				projectedGPUMinutes[state.job.ProjectID] += float64(state.job.GPUs * protectedRemaining)
			}
		}
	}

	for used < scenario.CapacityGPUs {
		candidates := make([]int, 0, len(states))
		for i, state := range states {
			if state.completed || selected[i] {
				continue
			}
			if running[i] || state.job.ArrivalMinute <= now {
				candidates = append(candidates, i)
			}
		}
		if len(candidates) == 0 {
			break
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			a, b := states[candidates[i]], states[candidates[j]]
			aScore := fairShareScore(a.job.ProjectID, now, scenario.LookbackMinutes, projects, history, projectedGPUMinutes)
			bScore := fairShareScore(b.job.ProjectID, now, scenario.LookbackMinutes, projects, history, projectedGPUMinutes)
			if math.Abs(aScore-bScore) > 1e-9 {
				return aScore < bScore
			}
			if a.job.ArrivalMinute != b.job.ArrivalMinute {
				return a.job.ArrivalMinute < b.job.ArrivalMinute
			}
			if a.job.Priority != b.job.Priority {
				return a.job.Priority > b.job.Priority
			}
			if a.job.ProjectID != b.job.ProjectID {
				return a.job.ProjectID < b.job.ProjectID
			}
			return a.job.ID < b.job.ID
		})

		chosen := -1
		for _, i := range candidates {
			if used+states[i].job.GPUs <= scenario.CapacityGPUs {
				chosen = i
				break
			}
		}
		if chosen < 0 {
			break
		}
		state := states[chosen]
		selected[chosen] = true
		used += state.job.GPUs
		reservedMinutes := scenario.MinimumRuntimeMinutes
		if state.remaining < reservedMinutes {
			reservedMinutes = state.remaining
		}
		projectedGPUMinutes[state.job.ProjectID] += float64(state.job.GPUs * reservedMinutes)
	}

	for i, state := range states {
		if !running[i] || selected[i] {
			continue
		}
		closeSegment(segments, state, now, "preempted")
		running[i] = false
		state.waitingSince = now
		state.preemptions++
		*preemptions++
		*events = append(*events, Event{
			TimeMinute: now,
			Type:       "preempted",
			JobID:      state.job.ID,
			ProjectID:  state.job.ProjectID,
			Reason:     "another project is further below its GPU-time budget",
		})
		states[i] = state
	}

	for i := range states {
		if !selected[i] || running[i] {
			continue
		}
		state := states[i]
		startJob(&state, i, running, now, events)
		states[i] = state
	}
}

func fairShareScore(projectID string, now, lookback int, projects map[string]Project, history []minuteUsage, projected map[string]float64) float64 {
	windowStart := now - lookback
	if windowStart < 0 {
		windowStart = 0
	}
	used := projected[projectID]
	for _, allocation := range history {
		if allocation.projectID == projectID && allocation.minute >= windowStart && allocation.minute < now {
			used += float64(allocation.gpus)
		}
	}
	return used / projects[projectID].BudgetShare
}

func startJob(state *jobState, index int, running map[int]bool, now int, events *[]Event) {
	resuming := state.started
	state.waitingMinutes += now - state.waitingSince
	if !resuming {
		state.firstStartMinute = now
		state.started = true
	} else {
		*events = append(*events, Event{TimeMinute: now, Type: "resumed", JobID: state.job.ID, ProjectID: state.job.ProjectID})
	}
	state.segmentStart = now
	running[index] = true
	if !resuming {
		*events = append(*events, Event{TimeMinute: now, Type: "started", JobID: state.job.ID, ProjectID: state.job.ProjectID})
	}
}

func runningGPUs(states []jobState, running map[int]bool) int {
	total := 0
	for i, state := range states {
		if running[i] {
			total += state.job.GPUs
		}
	}
	return total
}

func closeSegment(segments *[]Segment, state jobState, end int, reason string) {
	if end <= state.segmentStart {
		return
	}
	*segments = append(*segments, Segment{
		JobID:       state.job.ID,
		ProjectID:   state.job.ProjectID,
		StartMinute: state.segmentStart,
		EndMinute:   end,
		GPUs:        state.job.GPUs,
		EndReason:   reason,
	})
}

func nextArrival(states []jobState, now int) int {
	next := -1
	for _, state := range states {
		if state.completed || state.job.ArrivalMinute <= now {
			continue
		}
		if next < 0 || state.job.ArrivalMinute < next {
			next = state.job.ArrivalMinute
		}
	}
	return next
}

func calculateMetrics(s Scenario, projects map[string]Project, jobs []JobOutcome, segments []Segment, makespan, preemptions int) Metrics {
	totalGPUTime := 0
	usage := make(map[string]int, len(projects))
	firstAccess := make(map[string]int, len(projects))
	for projectID := range projects {
		firstAccess[projectID] = -1
	}
	for _, segment := range segments {
		gpuMinutes := (segment.EndMinute - segment.StartMinute) * segment.GPUs
		totalGPUTime += gpuMinutes
		usage[segment.ProjectID] += gpuMinutes
	}

	waits := make([]int, len(jobs))
	waitTotal := 0
	maxWait := 0
	for i, job := range jobs {
		waits[i] = job.QueueWaitMinutes
		waitTotal += job.QueueWaitMinutes
		if job.QueueWaitMinutes > maxWait {
			maxWait = job.QueueWaitMinutes
		}
		if firstAccess[job.ProjectID] < 0 || job.FirstStartMinute < firstAccess[job.ProjectID] {
			firstAccess[job.ProjectID] = job.FirstStartMinute
		}
	}
	sort.Ints(waits)
	p95 := 0
	if len(waits) > 0 {
		p95 = waits[int(math.Ceil(float64(len(waits))*0.95))-1]
	}
	meanWait := 0.0
	if len(jobs) > 0 {
		meanWait = float64(waitTotal) / float64(len(jobs))
	}
	utilization := 0.0
	if makespan > 0 {
		utilization = float64(totalGPUTime) / float64(s.CapacityGPUs*makespan) * 100
	}
	projectUsage := make([]ProjectUsage, 0, len(s.Projects))
	for _, project := range s.Projects {
		actualShare := 0.0
		if totalGPUTime > 0 {
			actualShare = float64(usage[project.ID]) / float64(totalGPUTime) * 100
		}
		projectUsage = append(projectUsage, ProjectUsage{
			ProjectID:            project.ID,
			ProjectName:          project.Name,
			BudgetShare:          project.BudgetShare,
			GPUMinutes:           usage[project.ID],
			WorkloadSharePercent: actualShare,
			FirstAccessMinute:    firstAccess[project.ID],
		})
	}
	return Metrics{
		CompletedJobs:        len(jobs),
		MakespanMinutes:      makespan,
		MeanQueueWaitMinutes: meanWait,
		P95QueueWaitMinutes:  p95,
		MaxQueueWaitMinutes:  maxWait,
		Preemptions:          preemptions,
		UtilizationPercent:   utilization,
		TotalGPUMinutes:      totalGPUTime,
		ProjectUsage:         projectUsage,
	}
}
