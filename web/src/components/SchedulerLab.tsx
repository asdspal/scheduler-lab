import { FormEvent, useEffect, useMemo, useState } from 'react'
import { apiScheduler } from '../api'
import type { SchedulerComparison, SchedulerControls, SchedulerSimulation } from '../types'
import './SchedulerLab.css'

const DEFAULT_CONTROLS: SchedulerControls = {
  project_a_share_percent: 50,
  minimum_runtime_minutes: 2,
}

const JOB_LABELS: Record<string, string> = {
  'aster-train': 'Aster training',
  'aster-debug': 'Aster debug',
  'boreal-train': 'Boreal training',
  'boreal-debug': 'Boreal debug',
}

const formatMinutes = (minutes: number) => `${minutes} min`

export default function SchedulerLab() {
  const [controls, setControls] = useState(DEFAULT_CONTROLS)
  const [lastRunControls, setLastRunControls] = useState(DEFAULT_CONTROLS)
  const [comparison, setComparison] = useState<SchedulerComparison | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    apiScheduler.compare(DEFAULT_CONTROLS)
      .then((result) => {
        if (!active) return
        setComparison(result)
        setLastRunControls(DEFAULT_CONTROLS)
      })
      .catch((err: unknown) => {
        if (active) setError(err instanceof Error ? err.message : 'Could not run the simulation.')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => { active = false }
  }, [])

  const settingsChanged = controls.project_a_share_percent !== lastRunControls.project_a_share_percent
    || controls.minimum_runtime_minutes !== lastRunControls.minimum_runtime_minutes

  const runComparison = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setLoading(true)
    setError('')
    try {
      const result = await apiScheduler.compare(controls)
      setComparison(result)
      setLastRunControls(controls)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not run the simulation.')
    } finally {
      setLoading(false)
    }
  }

  const downloadComparison = () => {
    if (!comparison || loading || settingsChanged) return

    const file = new Blob([JSON.stringify(comparison, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(file)
    const link = document.createElement('a')
    link.href = url
    link.download = 'scheduler-lab-comparison.json'
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  const maxMinutes = useMemo(() => {
    if (!comparison) return 1
    return Math.max(
      comparison.priority_first.metrics.makespan_minutes,
      comparison.budget_fair_share.metrics.makespan_minutes,
      1,
    )
  }, [comparison])

  const borealFirstStart = comparison
    ? {
        priority: outcomeFor(comparison.priority_first, 'boreal-train')?.first_start_minute ?? 0,
        fairShare: outcomeFor(comparison.budget_fair_share, 'boreal-train')?.first_start_minute ?? 0,
      }
    : null

  return (
    <main className="scheduler-page">
      <div className="scheduler-heading">
        <div>
          <h1>Scheduler Lab</h1>
          <p>Same job arrivals, two policies. See when each project gets GPU time.</p>
        </div>
        <span className="scheduler-badge">Synthetic scenario</span>
      </div>

      <form className="scheduler-controls" onSubmit={runComparison}>
        <div className="scheduler-control">
          <label htmlFor="project-a-share">Aster budget share <output>{controls.project_a_share_percent}%</output></label>
          <input
            id="project-a-share"
            type="range"
            min="10"
            max="90"
            step="5"
            value={controls.project_a_share_percent}
            onChange={(event) => setControls((current) => ({ ...current, project_a_share_percent: Number(event.target.value) }))}
            aria-describedby="project-share-help"
          />
          <div className="scheduler-range-labels"><span>Min</span><span>Max</span></div>
          <span id="project-share-help" className="scheduler-control-hint">
            Boreal receives {100 - controls.project_a_share_percent}%.
          </span>
        </div>
        <div className="scheduler-control scheduler-runtime-control">
          <label htmlFor="protected-runtime">Protected runtime <output>{controls.minimum_runtime_minutes} min</output></label>
          <input
            id="protected-runtime"
            type="range"
            min="1"
            max="10"
            step="1"
            value={controls.minimum_runtime_minutes}
            onChange={(event) => setControls((current) => ({ ...current, minimum_runtime_minutes: Number(event.target.value) }))}
            aria-describedby="runtime-help"
          />
          <div className="scheduler-range-labels"><span>Min</span><span>Max</span></div>
          <span id="runtime-help" className="scheduler-control-hint">
            A resumable job can be requeued after this minimum.
          </span>
        </div>
        <div className="scheduler-control scheduler-capacity">
          <span className="scheduler-control-label">Cluster capacity</span>
          <strong>{comparison?.scenario.capacity_gpus ?? 4} GPUs</strong>
          <span className="scheduler-control-hint">Fixed for this scenario.</span>
        </div>
        <div className="scheduler-actions">
          <button className="scheduler-run-button" type="submit" disabled={loading}>
            {loading ? 'Running…' : error && !comparison ? 'Retry comparison' : 'Run comparison'}
          </button>
          <button
            className="scheduler-export-button"
            type="button"
            disabled={!comparison || loading || settingsChanged}
            onClick={downloadComparison}
            title={settingsChanged ? 'Run the comparison to export the latest settings.' : 'Download the latest comparison as JSON.'}
          >
            Download JSON
          </button>
        </div>
      </form>

      {settingsChanged && !loading && (
        <p className="scheduler-pending" role="status">Inputs changed. Run the comparison to apply them.</p>
      )}
      {error && (
        <div className="scheduler-error" role="alert">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')}>Dismiss</button>
        </div>
      )}

      {loading && !comparison ? (
        <div className="scheduler-loading" role="status">Running both policies against the same synthetic workload…</div>
      ) : comparison ? (
        <>
          {borealFirstStart && (
            <p className="scheduler-finding">
              <strong>Boreal training gets its first slot at {formatMinutes(borealFirstStart.priority)}</strong>
              <span> with priority-first, compared with {formatMinutes(borealFirstStart.fairShare)} with budget fair-share.</span>
            </p>
          )}
          <section className="scheduler-comparison" aria-label="Policy comparison">
            <PolicyPanel
              title="Priority first"
              description="All jobs claim HIGH priority. FIFO breaks ties; running jobs finish without preemption."
              simulation={comparison.priority_first}
              scenario={comparison.scenario}
              maxMinutes={maxMinutes}
              loading={loading}
            />
            <PolicyPanel
              title="Budget fair-share"
              description="Lowest 12-minute GPU-time-to-budget ratio goes first; resumable jobs may requeue after protection."
              simulation={comparison.budget_fair_share}
              scenario={comparison.scenario}
              maxMinutes={maxMinutes}
              loading={loading}
            />
          </section>
          <div className="scheduler-legend">
            <span><i className="scheduler-dot scheduler-project-aster" />Aster</span>
            <span><i className="scheduler-dot scheduler-project-boreal" />Boreal</span>
            <span>Each lane uses the same minute scale.</span>
          </div>
          <p className="scheduler-note">
            Queue wait includes time before first start and time after requeue. P95 is nearest-rank across these four synthetic jobs.
            GPU-minute totals reflect this workload’s demand, not a universal fairness score. The model uses one-minute ticks and
            assumes requeued jobs keep completed work; checkpoint and restart costs are not modeled.
          </p>
        </>
      ) : (
        !error && <div className="scheduler-loading">No comparison is available yet.</div>
      )}
    </main>
  )
}

function PolicyPanel({
  title,
  description,
  simulation,
  scenario,
  maxMinutes,
  loading,
}: {
  title: string
  description: string
  simulation: SchedulerSimulation
  scenario: SchedulerComparison['scenario']
  maxMinutes: number
  loading: boolean
}) {
  const projectsByID = new Map(scenario.projects.map((project) => [project.id, project]))
  const marks = [0, 0.25, 0.5, 0.75, 1]

  return (
    <article className={`scheduler-policy${loading ? ' scheduler-policy-refreshing' : ''}`}>
      <header className="scheduler-policy-header">
        <div>
          <h2>{title}</h2>
          <p>{description}</p>
        </div>
        <span className="scheduler-policy-duration">{simulation.metrics.makespan_minutes} min total</span>
      </header>
      <div className="scheduler-metrics">
        <Metric label="Mean total wait" value={`${simulation.metrics.mean_queue_wait_minutes.toFixed(1)} min`} />
        <Metric label="P95 wait" value={`${simulation.metrics.p95_queue_wait_minutes} min`} />
        <Metric label="Preemptions" value={`${simulation.metrics.preemptions}`} />
        <Metric label="Utilization" value={`${simulation.metrics.utilization_percent.toFixed(1)}%`} sample />
      </div>
      <div className="scheduler-timeline">
        <div className="scheduler-axis" aria-hidden="true">
          <span className="scheduler-axis-label">Job / GPUs</span>
          <div className="scheduler-axis-marks">
            {marks.map((fraction) => (
              <span key={fraction}>{Math.round(maxMinutes * fraction)}m</span>
            ))}
          </div>
        </div>
        {scenario.jobs.map((job) => {
          const project = projectsByID.get(job.project_id)
          const segments = simulation.segments.filter((segment) => segment.job_id === job.id)
          const jobName = JOB_LABELS[job.id] ?? job.id
          const segmentSummary = segments.map((segment) => `${segment.start_minute}–${segment.end_minute} min`).join(', ')
          return (
            <div className="scheduler-job-row" key={job.id}>
              <div className="scheduler-job-label">
                <strong>{jobName}</strong>
                <span>{job.gpus} {job.gpus === 1 ? 'GPU' : 'GPUs'} · {job.duration_minutes} min work</span>
              </div>
              <div
                className="scheduler-track"
                role="img"
                aria-label={`${jobName}, ${project?.name ?? job.project_id}: ${segmentSummary || 'not scheduled'}`}
              >
                {segments.map((segment, index) => {
                  const left = (segment.start_minute / maxMinutes) * 100
                  const width = ((segment.end_minute - segment.start_minute) / maxMinutes) * 100
                  const label = `${project?.name ?? job.project_id}, ${segment.start_minute} to ${segment.end_minute} minutes${segment.end_reason === 'preempted' ? ', preempted and requeued' : ', completed'}`
                  return (
                    <span
                      className={`scheduler-segment ${segment.project_id === 'boreal' ? 'scheduler-project-boreal' : 'scheduler-project-aster'}${segment.end_reason === 'preempted' ? ' scheduler-segment-preempted' : ''}`}
                      key={`${segment.start_minute}-${index}`}
                      style={{ left: `${left}%`, width: `${Math.max(width, 0.6)}%` }}
                      title={label}
                    />
                  )
                })}
              </div>
            </div>
          )
        })}
      </div>
      <div className="scheduler-policy-footer">
        {simulation.metrics.project_usage.map((usage) => (
          <span key={usage.project_id}>
            <strong>{usage.project_name}</strong> {usage.gpu_minutes} GPU-min · {Math.round(usage.budget_share * 100)}% budget
          </span>
        ))}
      </div>
      <span className="visually-hidden">{simulation.metrics.completed_jobs} jobs completed.</span>
    </article>
  )
}

function Metric({ label, value, sample = false }: { label: string; value: string; sample?: boolean }) {
  return (
    <div className="scheduler-metric">
      <span>{label}</span>
      <strong>{value}{sample && <small> sample</small>}</strong>
    </div>
  )
}

function outcomeFor(simulation: SchedulerSimulation, jobID: string) {
  return simulation.jobs.find((outcome) => outcome.job_id === jobID)
}
