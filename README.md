# Shared Roguelike

Run the server from the repository root:

```sh
go run server.go
```

Open `http://localhost:9779`, create a room with a username, then share its room URL or code. Other players join with a username. To reconnect after losing a browser session, enter the same room code and username. The latest connection controls the existing player and replaces its previous session binding. Explicitly leaving abandons the player.

Rooms use one shared map. The host starts and finishes the game. All room and session state is held in memory and is lost when the server restarts. Idle sessions expire after 24 hours and idle rooms after two hours.

Usernames are case-insensitive, with surrounding whitespace ignored, and identify players within one room. Each room holds up to eight players. New players join while the room is in the lobby; existing players can reconnect during play or after the game finishes. When the host leaves, another remaining player becomes the host.

On first join, each player receives a random character name, starting health from 83 to 100, stamina from 50 to 100, and strength from 0.80 to 1.00. Hidden role and placeholder objective are assigned only when the host starts the game. Roles and objectives stay hidden from other players until the game is Finished, when results reveal all roles, objectives, winners, and the end reason. The interface shows the character name, while the username remains the reconnect identity. Reconnecting preserves the character and its current state.

## Gameplay

Players act in simultaneous lock-in rounds. During an active game, each living player locks one action per round. Locked actions are hidden from other players, dead players are skipped, and the round resolves atomically once every living player has locked an action. Rounds auto-advance after resolution. The game ends after round 20, when all crew are dead, or when the host finishes the game.

Players join in the lobby, move together on one shared map, and track items in an inventory capped at 6 items. Rooms hold at most 6 items. On start, placeholder roles are assigned: eliminate a target seat, kill an intruder, chart at least 20 rooms as a crew, recover a keycard and stay alive, or survive. Single-player games exclude the targeted kill-player role. Direct attacks target intruders only; players cannot directly target other players. The kill-player placeholder objective completes if the target is eliminated by intruders or the environment, not through direct PvP. Future area-of-effect items are the only allowed exception and must not be target-specific.

Doors start closed unless open or broken; closed doors block movement and throws. A key card toggles an unbroken adjacent door, and a broken door stays permanently open and cannot be closed. Destructible walls can be cleared by a charge; indestructible walls and empty passages cannot hold a charge.

Items spawn at most one per room using weighted outcomes: empty rooms are most common, `bandage` and `.38 special` ammo are more likely, and `charge`, `clapper`, `keycard`, `grenade`, and the unloaded `.38 revolver` are less common. Drops obey the 6-item room cap, and per-instance item state (heal/damage roll, ammo count, key-card uses, loaded rounds) survives pickup, drop, and snapshots.
- `bandage`: heals 15-20 health (rolled per item) up to 100; can heal the user or a living teammate in the same room.
- `charge`: placed on a closed unbroken door or destructible wall; it explodes after the next round's movement, dealing 15-30 damage to every player and intruder in the room on the placed side and breaking the barrier. The placer can move away first.
- `clapper`: thrown 1 or 2 rooms in a straight line through empty passages and open/broken doors; it adds 5 noise to the destination room. Walls and closed doors block throws.
- `.38 special` ammo: spawns in stacks of 4-7 and reloads a `.38 revolver` (capacity 6). One reload action can load any chosen number from 1 up to the ammo stack or free capacity; the remaining stack stays in inventory. The revolver is a placeholder weapon that spawns unloaded and does not fire yet.
- `keycard`: spawns with 2-5 uses, opens or closes an unbroken adjacent door, and decrements one use per toggle. A 0-use key card is unusable. Pickup still sets the keycard objective token and dropping the last keycard clears it. If any player has the keycard objective and no keycard exists on the map, a reachable keycard with rolled uses is added away from the start room.
- `grenade`: thrown 1 or 2 rooms like a clapper; deals 25-30 damage to every player and intruder in the target room and adds 8 noise there. Walls and closed doors block throws.

Direct attacks may only target intruders; area-of-effect attacks (charges and grenades) are not target-specific, and bandage healing may target a living same-room teammate. Armed charges are exposed in snapshots and JSON observations with their position, side, damage, and explosion round.

Intruders spawn in rooms farthest from the start and use base stats (health rolled 30-40, strength 1.0, stamina 100). Types are:
- `basic`: normal enemy with base stats.
- `enderlin`: base stats; moves through closed doors and has a 25% chance to move through a wall when it attempts to do so.
- `mother`: double base stats (health 60-80, strength 2.0, stamina 200); when it tries to move through a closed door, it stays put and breaks the door permanently.
- `cyborg`: base stats; disguised as an existing crew seat on the map, never as the viewing player's own seat, and has a 25% chance to spawn with a keycard (2-5 uses). It opens closed doors instead of moving through them until the keycard runs out of uses and breaks. Cyborgs do not spawn in single-player games.

After crew actions resolve, an intruder attacks a living player in its room if present; otherwise it moves toward the highest-noise room, or toward the nearest living player when no noise remains. Noise decays by one each round; moving, attacking, charge explosions, clappers, and grenades add noise. Only charted rooms show intruders and noise values in snapshots and on the chart.

## Routes

### HTML / HTMX

- `GET /healthz`: Plain-text health check used by container monitoring.
- `GET /`: Create or join room forms.
- `POST /rooms`: Create a room.
- `POST /rooms/join` and `POST /rooms/{code}/join`: Join or reconnect.
- `GET /rooms/{code}`: Room page or join form.
- `GET /rooms/{code}/state`: Current room fragment.
- `GET /rooms/{code}/events`: Authorized SSE stream of room changes.
- `POST /rooms/{code}/start`: The host starts the game and assigns roles and objectives.
- `POST /rooms/{code}/actions`: Lock one action for the current player. Form fields are `action` (`move`, `wait`, `pickup`, `drop_item`, `use_item`, `reload`, or `attack`; blank defaults to `move`), `direction` (`north`, `south`, `east`, or `west`), `item` (`bandage`, `charge`, `clapper`, `ammo_38`, `keycard`, `grenade`, or `revolver_38`), `weapon` (`revolver_38` for reload), `distance` (`1` or `2` for clapper/grenade throws), `count` (rounds loaded for reload), `target_kind` (`intruder` for attacks; `player` is allowed only for bandage healing and rejected for attacks), and `target_id`.
- `POST /rooms/{code}/resolve`: Host-only; fills missing living actions with `wait` and resolves the round. This is the host's AFK escape.
- `POST /rooms/{code}/finish`: The host finishes the game.
- `POST /rooms/{code}/leave`: Abandon the current player.
- `GET /test`: Template demo.

### JSON API

The same backend also exposes viewer-specific JSON endpoints authenticated with the session cookie. They return the complete observation needed by clients or AI players, including `room`, `viewer`, `crew`, `current_room`, `visible_intruders`, `visible_noise`, `legal_actions` with stable action IDs and request fields, `host_actions`, `armed_charges`, and revealed `results` only after `Finished`. The viewer includes `last_action_outcome` and `last_action_round` for its own most recently resolved action (including failed contested pickups), while other participants' outcomes stay private. Inventory and room item views include `name`, a rules/effect `description`, and applicable `count`, `uses`, `power`, `loaded`, and `capacity` fields; walls include `passable`, `door`, `destructible`, `open`, and `broken`. Visible intruder views include their `type`, viewer-specific cyborg `disguise_seat`, and `has_keycard`/`keycard_uses` while a keycard is active. Hidden roles and progress for other players are never exposed before `Finished`.

- `POST /api/rooms` body `{"username":"..."}` -> `201` observation + session cookie.
- `POST /api/rooms/join` body `{"code":"...","username":"..."}` -> `200` observation + session cookie.
- `GET /api/rooms/{code}/observation` -> `200` observation.
- `POST /api/rooms/{code}/start` -> `200` observation (host).
- `POST /api/rooms/{code}/actions` body `{"action_id":"..."}` or explicit action fields (`action`, `direction`, `item`, `weapon`, `distance`, `count`, `target_kind`, `target_id`) -> `200` observation.
- `POST /api/rooms/{code}/resolve` -> `200` observation (host AFK escape).
- `POST /api/rooms/{code}/finish` -> `200` observation (host).
- `POST /api/rooms/{code}/leave` -> `200` `{"left":true}`.

API errors are JSON: `{"error":{"code":"...","message":"..."}}` with the same HTTP statuses as the HTML routes. New mechanics should update `match.LegalActions`/`match.HostActions` and `gameapi.Observation` so they are exposed automatically in observations and `action_id` submissions; see `tools/agent-playtest/README.md` for the full schema.

## Local Dev Server And AI Playtest

For deterministic local testing, run the loopback-only dev server. It uses seed-derived room codes, maps, items, players, and roles and is not part of the production container:

```sh
go run ./cmd/devserver -address=http://127.0.0.1 -port=19779 -seed=1
```

`./run_test.sh` starts a fresh dev server on a free loopback port, runs a four-player playthrough with low-powered OpenAI-compatible chat agents against the JSON API, and writes `report.md`, `report.json`, `transcript.jsonl`, `observations.jsonl`, `final-observations.json`, and `server.log` under `playtest-reports/<timestamp>/`. Configure the model endpoint with `RUNE_AGENT_BASE_URL` and `RUNE_AGENT_MODEL` (plus optional `RUNE_AGENT_REASONING_EFFORT` and `RUNE_AGENT_API_KEY`); see `tools/agent-playtest/README.md` for options and defaults.

## Interface

The tactical interface follows the `web_roguelike` Paper mockup, with white normal walls, blue doors, purple hidden doors, and red destructible walls. Chart columns use letters, and row numbers run from top to bottom. Crew positions, exploration progress, and player vitals update from the shared match state. The object dock lists items in the current room. The active interface also shows the current round and locked-in count, move/wait and pickup/use/drop/reload/attack controls (including throw distance, teammate bandage targeting, and reload round count), item effects and stack/use state, visible-intruder threat panel, event log, results panel, and intruder and noise map markers.

Desktop layouts fill the available viewport height, with the object dock at the bottom. The chart, text, and controls grow together on larger displays. Smaller screens stack the panels and allow scrolling.

The interface uses vendored HTMX 4.0.0 and its `hx-sse` extension. Each room page keeps one SSE connection open. Match changes push a fresh, player-specific snapshot, which HTMX morphs into the existing interface. Idle connections receive transport keepalive comments without refreshing the interface. Reconnecting streams receive the latest snapshot, and replaced sessions return to the room's join page.

The vendored SSE extension includes a local fix for rejected reader cancellation during stream cleanup.

## Container

The repository includes a multi-stage `Dockerfile`, `.dockerignore`, and `.forgejo/workflows/container.yml` for publishing `git.skrittle.net/rebel_alliance/rune` from the `main` branch. The image runs as non-root user `rune`, listens on `0.0.0.0:8080` inside the container, serves `GET /healthz`, and copies the static assets into `/app/static`.

## Verification

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o /dev/null .
bun test tools/agent-playtest
```

`./run_test.sh` performs a live multi-agent playtest and calls the configured model endpoint.

With the server running, execute `scripts/test-rooms.playwright.js` through the Playwright MCP `browser_run_code_unsafe` tool using its `filename` parameter. The suite uses independent browser contexts to check shared maps, room isolation, movement, reconnects after losing cookies, previous-session revocation, host transfer, and room closure.

Execute `scripts/test-paper-ui.playwright.js` with the same tool to check viewport filling and scaling, wall colors and thickness, crew alignment, object inspection during SSE updates, movement readouts, and responsive layouts.

Execute `scripts/test-sse.playwright.js` to check HTMX 4, idle connection stability, pushed updates, reconnects, session replacement, and action feedback.

Execute `scripts/test-sse-cleanup.playwright.js` to check that a stale action response cannot reenable movement after a newer finished-game update.
