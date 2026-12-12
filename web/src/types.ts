export interface SchedulerControls {
  project_a_share_percent: number
  minimum_runtime_minutes: number
}

export interface SchedulerJob {
  id: string
  project_id: string
  arrival_minute: number
  duration_minutes: number
  gpus: number
  priority: number
  resumable: boolean
}

export interface SchedulerProject {
  id: string
  name: string
  budget_share: number
}

export interface SchedulerScenario {
  name: string
  capacity_gpus: number
  lookback_minutes: number
  minimum_runtime_minutes: number
  projects: SchedulerProject[]
  jobs: SchedulerJob[]
}

export interface SchedulerSegment {
  job_id: string
  project_id: string
  start_minute: number
  end_minute: number
  gpus: number
  end_reason: string
}

export interface SchedulerJobOutcome {
  job_id: string
  project_id: string
  first_start_minute: number
  completion_minute: number
  queue_wait_minutes: number
  preemptions: number
}

export interface SchedulerProjectUsage {
  project_id: string
  project_name: string
  budget_share: number
  gpu_minutes: number
  workload_share_percent: number
  first_access_minute: number
}

export interface SchedulerMetrics {
  completed_jobs: number
  makespan_minutes: number
  mean_queue_wait_minutes: number
  p95_queue_wait_minutes: number
  max_queue_wait_minutes: number
  preemptions: number
  utilization_percent: number
  total_gpu_minutes: number
  project_usage: SchedulerProjectUsage[]
}

export interface SchedulerSimulation {
  policy: 'priority_first' | 'budget_fair_share'
  metrics: SchedulerMetrics
  segments: SchedulerSegment[]
  events: { time_minute: number; type: string; job_id: string; project_id: string; reason?: string }[]
  jobs: SchedulerJobOutcome[]
}

export interface SchedulerComparison {
  scenario: SchedulerScenario
  priority_first: SchedulerSimulation
  budget_fair_share: SchedulerSimulation
}
