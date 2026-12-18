# Pocket Autopilot Cyber

A minimal, self-hosted **multi-agent autonomous security-exploration console** with a
**native Android** front-end. It reimplements the core idea of
[ScopeWeaver](https://github.com/cskwork/scopeweaver): an LLM planner decomposes a scoped
goal into intents, a pool of worker agents run real recon/testing tools, and results flow
into a two-graph model (assets + exploration) that the phone watches live.

> ⚠️ **Authorized use only.** Operate exclusively against systems you own or are explicitly
> permitted to test. Every task requires an in-scope allow rule and an authorization
> acknowledgement. Destructive commands and out-of-scope targets are **gated behind human
> approval** that you grant from the app. This tool is for authorized penetration testing,
> CTFs, and isolated lab research — nothing else.

## Architecture

```
Android app  ──REST+SSE──▶  Go backend  ──▶  PostgreSQL
(Compose)                   (engine: planner + workers)
                            └─ LLM provider (Anthropic / OpenAI / Ollama)
```

- **Asset graph** (per project): `root_domain | subdomain | ip | service | app | endpoint`.
- **Exploration graph** (per task): `goal | intent | fact | finding | hint` with
  `spawns | derived_from | yields | proves` edges, linked to assets by anchors.
- **Agents:** `goals` (scope extraction) → `planner` (the only intent generator) →
  `worker` pool (claim one intent, run tools, write back) → repeat until `prove_goal`
  or convergence.
- **Guard:** mandatory scope (allow/block, block overrides allow, fuzzy domain + CIDR) and
  a default-on destructive-command gate; blocked actions become approval requests.

## Run the backend

```bash
cp .env.example .env            # set POSTGRES_PASSWORD and your LLM key
docker compose up -d --build
curl localhost:8787/api/health  # {"status":"ok","setup_complete":false}
```

First run: `POST /setup` creates the admin account (or do it from the app). Configure the
LLM provider in the app's Settings, or via env (`PA_LLM_PROVIDER`, `ANTHROPIC_API_KEY`, …).

### Backend without Docker

```bash
cd server
cp config.example.json config.json   # edit DB + LLM
go build ./cmd/pocketautopilot && ./pocketautopilot
go test ./...                         # unit tests (scope/gate logic)
```

## Build the Android app

Open `android/` in Android Studio and Run, or from the CLI:

```bash
cd android
./gradlew :app:assembleDebug
# APK: app/build/outputs/apk/debug/app-debug.apk
```

In the app: **Connect** to your server URL (use `http://10.0.2.2:8787` from the emulator),
log in / create the admin account, then create a scoped task and watch it run live.

## API summary

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/health` | liveness + setup state |
| POST | `/setup` / `/api/login` | admin bootstrap / login (JWT) |
| GET/POST | `/api/tasks` | list / create (goal + scope + `authorized`) |
| GET | `/api/tasks/{id}` | task detail |
| POST | `/api/tasks/{id}/pause`·`/resume` | engine control |
| GET | `/api/tasks/{id}/events` | **SSE** live stream (`?token=`) |
| GET | `/api/tasks/{id}/graph`·`assets`·`findings`·`steps`·`scope` | reads |
| POST | `/api/tasks/{id}/scope` | add scope rule |
| GET | `/api/tasks/{id}/approvals` | pending approvals |
| POST | `/api/approvals/{id}/approve`·`/deny` | human-in-the-loop decision |
| GET/PUT | `/api/config/llm`·`/api/config/agents` | provider + worker count |

See [PROVENANCE.md](PROVENANCE.md) for design origin and licensing notes.
