import type { SchedulerComparison, SchedulerControls } from './types'

export const apiScheduler = {
  async compare(controls: SchedulerControls): Promise<SchedulerComparison> {
    const response = await fetch('/scheduler/simulate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(controls),
    })

    if (!response.ok) {
      const body = await response.json().catch(() => null) as { error?: string } | null
      throw new Error(body?.error ?? `Simulation request failed (${response.status}).`)
    }

    return await response.json() as SchedulerComparison
  },
}
