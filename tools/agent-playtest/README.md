# Rune AI Agent Playtest

Runs a local deterministic devserver and drives a full multi-player playthrough
with low-powered OpenAI-compatible chat agents. Each agent receives a compact
viewer-specific observation plus legal action IDs, locks one action per round,
and writes a structured post-game bug/confusion/suggestion report after the
revealed results.

## Quick Start

From the repository root:

```sh
./run_test.sh
```

`run_test.sh` builds `./cmd/devserver`, starts it on a free loopback port with a
seed, runs the harness with four agents by default, and writes:

- `playtest-reports/<timestamp>/report.md` — human summary and agent reports
- `playtest-reports/<timestamp>/report.json` — structured metadata/results/timeline/anomalies/reports
- `playtest-reports/<timestamp>/transcript.jsonl` — setup, LLM responses, actions, and errors
- `playtest-reports/<timestamp>/observations.jsonl` — per-step viewer observations
- `playtest-reports/<timestamp>/final-observations.json` — final observations for every player
- `playtest-reports/<timestamp>/server.log` — local devserver log

The server is killed automatically when the script exits. Reports contain no
API keys.

## Agent Model Configuration

The harness uses an OpenAI-compatible `POST /v1/chat/completions` endpoint. It
never logs or writes `RUNE_AGENT_API_KEY`.

For OpenCode Go, use the Go inference endpoint and OpenCode's API key (the harness sends `User-Agent: rune-agent-playtest/1.0`, a stable per-agent `x-opencode-session` header, and optional `reasoning_effort`):

```sh
RUNE_AGENT_BASE_URL=https://opencode.ai/inference/go/openai/v1 \
RUNE_AGENT_MODEL=deepseek-v4.1-flash \
RUNE_AGENT_REASONING_EFFORT=medium \
RUNE_AGENT_API_KEY="$OPENCODE_API_KEY" \
./run_test.sh
```

Environment variables:

- `RUNE_AGENT_BASE_URL`: base URL including `/v1` (default `http://10.0.0.85:9292/v1`)
- `RUNE_AGENT_MODEL`: chat model ID; if omitted the harness queries `/models`
  and picks the first eligible text model
- `RUNE_AGENT_REASONING_EFFORT`: optional `reasoning_effort` request field
  (e.g. `low`, `medium`, `high`); also available as `--reasoning-effort`
- `RUNE_AGENT_API_KEY`: optional bearer token
- `RUNE_SEED`: deterministic server seed (default `1`)
- `RUNE_REPORT_DIR`: report directory
- `RUNE_PORT`: fixed loopback port instead of a free port

Examples:

```sh
RUNE_AGENT_MODEL=qwen3-4b ./run_test.sh
RUNE_AGENT_BASE_URL=http://127.0.0.1:11434/v1 RUNE_AGENT_MODEL=llama3.2:3b ./run_test.sh --players 4
RUNE_SEED=42 RUNE_REPORT_DIR=playtest-reports/seed42 ./run_test.sh --max-turns 140
```

Harness options (`./run_test.sh --help` also shows them via the harness):

- `--players N` (default 4, 1-8)
- `--max-turns N` (default 120)
- `--agent-retries N` (default 2; invalid JSON/failed responses retry then fall back to `wait`)
- `--agent-timeout-ms N` (default 60000)
- `--agent-concurrency N` (default 4)
- `--temperature X` (default 0.6)
- `--max-tokens N` (default 1024)
- `--report-max-tokens N` (default 4096)
- `--model NAME`, `--llm-base-url URL`, `--llm-retries N`
- `--verbose`

## Manual Dev Server

The devserver uses deterministic room codes, maps, items, players, and roles
from `-seed`, binds loopback, and serves the same HTML UI plus the JSON `/api`
endpoints used by agents:

```sh
go run ./cmd/devserver -address=http://127.0.0.1 -port=19779 -seed=1
```

Then point a browser at `http://127.0.0.1:19779` or run the harness manually:

```sh
bun run tools/agent-playtest/playtest.ts --base-url http://127.0.0.1:19779 --seed 1
```

## JSON API

These endpoints are part of the normal backend (also available in production,
authenticated by the session cookie) and expose the same `match.Snapshot` data
used by the HTML UI:

- `POST /api/rooms` body `{"username":"..."}` -> `201` Observation + session cookie
- `POST /api/rooms/join` body `{"code":"...","username":"..."}` -> `200` Observation + session cookie
- `GET /api/rooms/{code}/observation` -> `200` Observation
- `POST /api/rooms/{code}/start` -> `200` Observation (host)
- `POST /api/rooms/{code}/actions` body `{"action_id":"..."}` or explicit action fields (`action`, `direction`, `item`, `weapon`, `distance`, `count`, `target_kind`, `target_id`) -> `200` Observation
- `POST /api/rooms/{code}/resolve` -> `200` Observation (host AFK escape)
- `POST /api/rooms/{code}/finish` -> `200` Observation (host)
- `POST /api/rooms/{code}/leave` -> `200` `{"left":true}`

Errors are JSON: `{"error":{"code":"...","message":"..."}}` with the same HTTP
statuses as the HTML routes. Observation includes `room`, `viewer`, `crew`,
`current_room`, `visible_intruders`, `visible_noise`, `legal_actions` (with IDs
and request fields), `host_actions`, `armed_charges`, and `results` only after
`Finished`. The viewer carries `last_action_outcome` and `last_action_round`
for its own most recently resolved action; other participants' outcomes stay
private. Inventory and room item views carry `name`, a rules/effect
`description`, and applicable `count`, `uses`, `power`, `loaded`, and `capacity`
fields. Visible intruder views carry `type`, a viewer-specific `disguise_seat`
for cyborgs, and `has_keycard`/`keycard_uses` while a cyborg keycard is active.
Walls carry `passable`, `door`, `destructible`, `open`, and `broken`;
closed doors block movement and throws. Prompts render item descriptions/counts,
door state, the viewer's last action result, finished/lobby status wording, and
the simultaneous-resolution and indirect kill-objective rules so agents can
discover bandage healing/targets, damage rolls, key-card uses, ammo stacks,
contested pickups, reload counts, and delayed charge explosions. Other players'
hidden roles/keycard state/objective progress are not exposed before `Finished`.

Adding a new game mechanic should update `match.LegalActions`/`match.HostActions`
and the `gameapi.Observation` DTO; API clients then discover the new action IDs
and state fields without new bespoke endpoints.

## Unit Tests

```sh
go test ./...
bun test tools/agent-playtest
```

`./run_test.sh` is the live playtest command; the unit tests do not call any
model endpoint.
