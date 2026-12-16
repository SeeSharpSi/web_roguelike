# web_roguelike

## Commands

- `go.mod` declares Go `1.23.3`.
- Run from the repository root: `go run server.go`, default `http://localhost:9779`. Static assets resolve from `./static`.
- `-address` requires a URL scheme: `go run server.go -address=http://localhost -port=8080`.
- Local deterministic dev server: `go run ./cmd/devserver -address=http://127.0.0.1 -port=19779 -seed=1`. It is loopback-only, uses `match.NewSeededRegistry`, and serves the JSON `/api` routes; do not add it to the production image.
- AI playtest automation: `./run_test.sh` starts a fresh devserver and drives multiple OpenAI-compatible agents via `tools/agent-playtest/`. Reports go to `playtest-reports/<timestamp>/` (ignored by Git); configure `RUNE_AGENT_BASE_URL`, `RUNE_AGENT_MODEL`, optional `RUNE_AGENT_REASONING_EFFORT`, and optional `RUNE_AGENT_API_KEY`. It calls an external model endpoint; do not run it unless requested.
- Build check: `go build -o /dev/null .`. `go build .` overwrites the tracked `web_roguelike` binary.
- Verify with `go test ./...` and `go vet ./...`. Focus game logic with `go test ./game`, rendering with `go test ./templ`, API/legal actions with `go test ./gameapi ./match ./handlers`.
- Harness unit tests without model/network: `bun test tools/agent-playtest`.
- Verify multiplayer synchronization with `go test -race ./match ./session ./handlers`.
- Single map regression: `go test ./game -run '^TestGenerateMapWallQuotasAndConnectivity$'`.

## Templates

- Edit `templ/*.templ`; checked-in `templ/*_templ.go` files are generated. Do not edit generated files manually.
- Match the generator to templ runtime `v0.3.906`: `go install github.com/a-h/templ/cmd/templ@v0.3.906`.
- After template edits, run `templ generate` from the repository root before build/test and include generated-file changes.
- Include regenerated map output when changing its source. Shared walls render once at 3px thickness: normal walls `#E8DEC3`, doors `#4AA6C8`, and destructible walls `#D85B52`.

## Execution and sessions

- `server.go` wires handlers in `handlers/`, an identity-only `session.Manager`, and a shared-game `match.Registry`. Templates render independent match snapshots; `game/` owns generation, roles, items, enemy/path/wall helpers, and movement rules; `match/` owns simultaneous round resolution, intruders, and noise.
- JSON API handlers live in `handlers/api.go` and return `gameapi.Observation` built from `match.Snapshot`. `match.LegalActions` and `match.HostActions` are the single source of discoverable action IDs/labels used by API clients; when adding a mechanic, extend validation/resolution, these action lists, and `gameapi.Observation` so it is exposed automatically (including by `action_id` action submissions and the agent playtest).
- `cmd/devserver` is a loopback local dev entrypoint using `match.NewSeededRegistry(seed)` (deterministic room codes, maps, items, players, roles); production uses `server.go`/`NewRegistry()`.
- `tools/agent-playtest/` is a dependency-free Bun harness that drives players through the JSON API with OpenAI-compatible chat models, checks observation invariants, records transcripts, and writes post-game bug reports. Its unit tests must not call a model endpoint; `run_test.sh` is the live playtest command.
- Room creation and joining use a username. Normalized usernames identify players within one match; joining an existing username reconnects to that player's state and replaces the previous session binding.
- A match owns one map and separate players. Game actions and snapshots authorize the requesting session and synchronize access through a per-match mutex.
- `POST /rooms/{code}/actions` locks one action through `SubmitAction` (action, direction, item, target_kind, target_id; blank action defaults to move). `POST /api/rooms/{code}/actions` also accepts either explicit fields or an `action_id` from `legal_actions` and returns the updated JSON observation. `POST /rooms/{code}/resolve` is host-only and calls `ResolvePending` to fill missing living actions with wait and resolve the round. Existing start, finish, leave, events, state, and `/api` routes remain.
- Session access returns copies. Match snapshots must deep-copy map rooms, room pointers, room items, player inventories, event log, noise map, and intruders before releasing the match lock. Hidden data must be redacted per viewer: other players' roles, found-keycard state, and intruder kills stay hidden until Finished, locked actions are never exposed (only locked flags), and snapshots only include noise and intruders in charted rooms.
- Sessions and matches are process-local and disappear on restart. Background cleanup removes sessions idle for 24 hours and matches idle for two hours; expiring a session does not delete its player.
- Room updates use HTMX 4.0.0 with its vendored `hx-sse` extension. Keep the stream element outside the morphed room state. Broadcast match revision changes under the match lock; render authorized snapshots after releasing it. Keepalive comments must not refresh the interface.
- The vendored SSE extension handles rejected reader cancellation during cleanup. Preserve this local fix when updating the extension.
- New players join only in the lobby. Existing players can reconnect after the game starts or finishes. Explicitly leaving abandons the player; the host transfers to a remaining player.

## Game quirks

- Generation methods are `Generate_player`, `Generate_room`, and `Generate_map`. Room/map generation accepts an optional `*rand.Rand` from `math/rand/v2`; use `rand.New(rand.NewPCG(seed1, seed2))` for deterministic tests.
- `Generate_player` assigns character name, health, stamina, strength, and alive state at first join, resetting role, inventory, keycard state, and intruder kills. Roles and placeholder objectives are assigned only at `Start` via `game.AssignRoles` into `Player.Role` (`Kind` and 1-based `TargetSeat` for `kill_player`); single-player games exclude `kill_player`. Roles: kill player seat, kill intruder, explore sector (`RequiredExploreRooms = 20` charted rooms), recover a keycard and stay alive (`FoundKeycard`), or survive. Direct attacks may only target intruders; players cannot directly target other players (including same-room players). The kill-player placeholder objective completes when the target seat is eliminated by intruders or the environment, not through direct PvP. Future area-of-effect items are the only allowed exception and must not be target-specific.
- Simultaneous rounds use `match.SubmitAction` and host-only `match.ResolvePending`. Each living player locks one action per round; dead players are skipped; locked actions stay hidden (snapshots expose only `Locked`). When every living player is locked, `resolveRoundLocked` resolves all actions atomically, runs intruders, decays noise, checks end conditions, auto-advances the round, and clears locks. Leaving during an active match also resolves when all remaining living players are locked.
- Match end conditions: all crew dead (`The crew was eliminated.`), round limit `DefaultMaxRounds = 20` (`The round limit was reached.`), or host Finish (`The host ended the game.`). `finishMatchLocked` computes `ObjectiveComplete` and `Winner` for every player; Finished snapshots reveal all roles, objectives, winners, and `EndReason` in the results panel.
- Placeholder item rules/constants (`game/items.go`, `match/actions.go`): `MaxInventory = 6`, `MaxRoomItems = 6`, `HealAmount = 25` (med_gel capped at 100 health), `ChargeDamage = 100` (charge destroys a destructible wall in the chosen direction), clapper throws `ClapperNoise = 5` into an adjacent passable room, and keycard is a passive objective token (pickup sets `FoundKeycard`; drop clears it if no keycard remains). Noise constants: move 1, attack 2, charge 3, clapper 5; noise decays by 1 each round. Crew `attack` actions only target alive intruders in the actor's room and deal intruder damage; `TargetPlayer` is reserved and rejected with `ErrInvalidAction`.
- Placeholder intruders (`game/enemies.go`, `match/actions.go`): spawn count `1 + (crew-1)/2` in non-start rooms farthest from start; `IntruderHealth = 50`, `IntruderStrength = 1.0`, `IntruderBaseDamage = 10`, `PlayerBaseDamage = 20` scaled by strength and rounded with a minimum of 1. After crew resolution, an intruder attacks a living player in its room if present; otherwise it moves one passable step toward the highest-noise room, or toward the nearest living player if there is no noise. If any player has the keycard role and no keycard exists on the map, `ensureKeycardLocked` places a reachable keycard away from the start room.
- Shared walls are stored as values in both adjacent rooms; update both sides together.
- Map coordinates have `(0,0)` at bottom-left; `templ/map.templ` renders Y in descending order.
- The tactical chart labels columns alphabetically and screen rows from top to bottom. A displayed row number is `Map.Length - Position.Y`.
- The frontend follows the read-only `web_roguelike` Paper mockup. Keep its visual palette and panel proportions while binding HUD values to real match snapshots. Active UI includes round and locked counts, move/wait/pickup/use/drop/attack controls, inventory, visible-intruder threat panel, event log (most recent 20 displayed), results panel, and intruder/noise map markers.
- Desktop room layouts fill the viewport, with the object dock below the workspace. Scale the chart and HUD together on larger displays; retain document scrolling on smaller screens.
