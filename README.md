# Scheduler Lab

Scheduler Lab is a self-contained simulator for comparing two GPU scheduling policies on a deterministic synthetic workload. It includes a Go simulation engine, CLI, JSON API, and React interface.

It does not connect to Kubernetes or another cluster, start real jobs, or include production workload data.

## Quick start

Requirements: Go 1.22 or newer, Node.js, and npm.

Run the Go tests and CLI:

```sh
go test ./...
go run ./cmd/scheduler-sim
go run ./cmd/scheduler-sim --json
```

Build and serve the web app:

```sh
cd web
npm ci
npm run build
cd ..
go run ./cmd/server
```

Open <http://127.0.0.1:8080>. The server binds to loopback by default. Set `SCHEDULER_ADDR` to change its listen address.

For frontend development, start the API server in one terminal and Vite in another:

```sh
go run ./cmd/server
```

```sh
cd web
npm ci
npm run dev
```

Open <http://127.0.0.1:5173>. Vite proxies `/scheduler` requests to the Go server at `127.0.0.1:8080` by default. Set `SCHEDULER_API_TARGET` before `npm run dev` if the API server uses another address.

## Workload and policies

The built-in **Priority inflation** scenario has four GPUs, a 12-minute fair-share lookback, and two projects: Aster and Boreal. Its four resumable jobs all have the same high priority. Aster submits a 3-GPU, 16-minute training job and a 1-GPU, 6-minute debug job at minute 0. Boreal submits a 3-GPU, 12-minute training job at minute 1 and a 1-GPU, 5-minute debug job at minute 2.

The simulator compares:

- **Priority first**, which schedules available jobs by priority.
- **Budget fair-share**, which accounts for each project's recent GPU-time against its configured share and can preempt resumable jobs.

The controls set Aster's GPU-time budget share (10–90%, default 50%) and a minimum protected runtime before a job can be preempted (1–10 minutes, default 2). The CLI accepts them as `--project-a-share` and `--minimum-runtime`; the web app exposes the same controls and can download the latest comparison as JSON. Export is disabled when the inputs have changed but have not been rerun.

With the default controls, Boreal's training job first gets GPUs at minute 16 under priority-first and minute 2 under budget fair-share. Fair-share also produces more preemptions and a higher mean queue wait in this scenario. The result is a trade-off for this workload, not evidence that either policy is universally better.

## CLI and API

CLI options:

```sh
go run ./cmd/scheduler-sim --project-a-share 60 --minimum-runtime 3
go run ./cmd/scheduler-sim --json
```

The server exposes `POST /scheduler/simulate`. Send one JSON object:

```json
{
  "project_a_share_percent": 50,
  "minimum_runtime_minutes": 2
}
```

The response contains the scenario plus both simulations, including metrics, job outcomes, timeline segments, and scheduling events. Unknown fields, malformed JSON, and out-of-range controls return a JSON error.

## Model boundaries

This is an educational, deterministic, minute-based model. It focuses on project GPU-time budgets, a bounded lookback window, and minimum runtime protection. It does not model cluster placement, GPU types, startup or checkpoint costs, communication overhead, failures, or real preemption latency. It should not be used as a production scheduler or as a substitute for replaying representative workload traces.
