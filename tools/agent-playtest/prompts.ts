import { extractJsonObject, type ChatMessage } from "./llm";
import type {
  AgentActionChoice,
  AgentBug,
  AgentHistoryEntry,
  AgentReport,
  ItemInfo,
  LegalAction,
  Observation,
  WallInfo,
} from "./types";

function lineOrNone(label: string, values: string[]): string {
  return `${label}: ${values.length > 0 ? values.join(", ") : "none"}`;
}

function wallSummary(wall: WallInfo): string {
  const health = wall.type === "destructible" && wall.health ? ` (${wall.health} integrity)` : "";
  let state = "";
  if (wall.door) {
    state = wall.broken ? " broken" : wall.open ? " open" : " closed";
  }
  return `${wall.type}${health}${state} [${wall.passable ? "passable" : "blocked"}]`;
}

function itemSummary(item: ItemInfo): string {
  const details: string[] = [];
  if (item.count !== undefined && item.count > 0) details.push(`x${item.count}`);
  if (item.uses !== undefined) details.push(`${item.uses} uses`);
  if (item.power !== undefined && item.power > 0) details.push(`power ${item.power}`);
  if (item.capacity !== undefined && item.capacity > 0) {
    details.push(`loaded ${item.loaded ?? 0}/${item.capacity}`);
  }
  const meta = details.length > 0 ? ` [${details.join(", ")}]` : "";
  const description = item.description ? ` — ${item.description}` : "";
  return `${item.name}${meta}${description}`;
}

export function intruderSummary(intruder: {
  id: string;
  type: string;
  health: number;
  position: { coordinate: string };
  disguise_seat?: number;
  has_keycard?: boolean;
  keycard_uses?: number;
}): string {
  const disguise = intruder.disguise_seat ? ` disguised as P${intruder.disguise_seat}` : "";
  const keycard =
    intruder.has_keycard && intruder.keycard_uses
      ? ` keycard ${intruder.keycard_uses} uses`
      : "";
  return `${intruder.id} (${intruder.type}${disguise}${keycard}, HP ${intruder.health}, at ${intruder.position.coordinate})`;
}

function formatObservationForPrompt(obs: Observation, history: AgentHistoryEntry[]): string {
  const lines: string[] = [];
  lines.push(`Round: ${obs.room.round}/${obs.room.max_rounds} | Status: ${obs.room.status}`);
  lines.push(
    `You: P${obs.viewer.seat} ${obs.viewer.username} ("${obs.viewer.character_name}") | ${obs.viewer.alive ? "ALIVE" : "DEAD"} | HP ${obs.viewer.health}, stamina ${obs.viewer.stamina}, strength ${obs.viewer.strength} | at ${obs.viewer.position.coordinate} (${obs.viewer.position.x},${obs.viewer.position.y})`,
  );
  if (obs.room.status === "active") {
    lines.push(`You are ${obs.viewer.locked ? "LOCKED IN for this round" : "not locked in yet"}.`);
  } else if (obs.room.status === "finished") {
    lines.push("The game is finished; no further actions can be locked.");
  } else if (obs.room.status === "lobby") {
    lines.push("The game is in the lobby; waiting for the host to start.");
  } else {
    lines.push(`Room status: ${obs.room.status}.`);
  }
  if (obs.viewer.role) {
    const target =
      obs.viewer.role.target_seat && obs.viewer.role.target_seat > 0
        ? ` (target P${obs.viewer.role.target_seat})`
        : "";
    lines.push(`Your hidden role: ${obs.viewer.role.label}${target}`);
    lines.push(`Your objective: ${obs.viewer.role.objective}`);
  } else {
    lines.push("Your hidden role/objective: not assigned yet.");
  }
  lines.push(lineOrNone("Your inventory", obs.viewer.inventory.map(itemSummary)));
  lines.push(`Found keycard: ${obs.viewer.found_keycard ? "yes" : "no"} | Intruders killed: ${obs.viewer.intruders_killed}`);
  if (obs.viewer.last_action_outcome) {
    const roundTag = obs.viewer.last_action_round ? ` (round ${obs.viewer.last_action_round})` : "";
    lines.push(`Your last resolved action result${roundTag}: ${obs.viewer.last_action_outcome}`);
  }

  const room = obs.current_room;
  lines.push(`Current room ${room.position.coordinate}:`);
  lines.push(
    `  Walls: N: ${wallSummary(room.walls.north)}; S: ${wallSummary(room.walls.south)}; E: ${wallSummary(room.walls.east)}; W: ${wallSummary(room.walls.west)}`,
  );
  lines.push(lineOrNone("  Room items", room.items.map(itemSummary)));
  lines.push(`  Noise: ${room.noise}`);
  lines.push(
    lineOrNone(
      "  Intruders here",
      room.intruders.map(intruderSummary),
    ),
  );

  lines.push("Crew:");
  for (const member of obs.crew) {
    const tags: string[] = [];
    if (member.is_viewer) tags.push("you");
    if (member.is_host) tags.push("host");
    if (member.locked) tags.push("locked in");
    lines.push(
      `  P${member.seat} ${member.username} "${member.character_name}": ${member.alive ? "ALIVE" : "DEAD"}, HP ${member.health}, at ${member.position.coordinate}${tags.length ? ` [${tags.join(", ")}]` : ""}`,
    );
  }

  lines.push(
    lineOrNone(
      "Visible intruders",
      obs.visible_intruders.map(intruderSummary),
    ),
  );
  lines.push(
    lineOrNone(
      "Visible noise",
      obs.visible_noise.map((entry) => `${entry.position.coordinate}:${entry.amount}`),
    ),
  );
  lines.push(
    lineOrNone(
      "Armed charges (explode next round after movement)",
      (obs.armed_charges ?? []).map(
        (charge) =>
          `${charge.direction} side of ${charge.position.coordinate}: ${charge.damage} damage, explodes round ${charge.explodes_round}`,
      ),
    ),
  );
  lines.push(`Charted rooms: ${obs.room.charted_rooms}/${obs.room.total_rooms}`);

  const recentActions = history.slice(-4);
  if (recentActions.length > 0) {
    lines.push("Your recent locked actions:");
    for (const entry of recentActions) {
      lines.push(
        `  Round ${entry.round}: ${entry.action_id} (${entry.label})${entry.reason ? ` — ${entry.reason}` : ""}${entry.outcome ? ` [${entry.outcome}]` : ""}`,
      );
    }
  }

  const recentLog = obs.room.log.slice(-8);
  if (recentLog.length > 0) {
    lines.push("Recent public log:");
    for (const entry of recentLog) {
      lines.push(`  - ${entry}`);
    }
  }

  lines.push(obs.room.status === "active" ? "Legal actions you may lock now:" : "Legal actions available:");
  if (obs.legal_actions.length === 0) {
    lines.push("  (none)");
  } else {
    for (const action of obs.legal_actions) {
      lines.push(`  - ${action.id}: ${action.label}`);
    }
  }
  return lines.join("\n");
}

const TURN_SYSTEM_PROMPT = `You are playing Rune, a multiplayer simultaneous-action hidden-role survival game.
Each round every living player secretly locks exactly ONE action. Once all living players have locked, all locked actions resolve simultaneously in that round; the round counter advances to the next round afterward. All moves resolve simultaneously, so chasing a moving player can swap rooms or oscillate across rounds. Intruders act after crew actions, then noise decays. The game ends after round 20, when all crew are dead, or when the host finishes.
You control only your own player. You know only your own hidden role/objective and the information shown in the observation; other players' roles are secret.
Pursue your objective and keep your character alive. Use only an action_id from the "Legal actions you may lock now" list. Item effects, ammo/use counts, and door states are listed in the observation; area-of-effect items can hurt teammates too. Direct attacks may only target intruders: players cannot directly attack each other, and a kill-player objective completes only when the target is eliminated indirectly by intruders, hazards, or non-target-specific area effects. Only one living player can take a contested room item; check "Your last resolved action result" for failed pickups or other action outcomes. Intruders come in four types: basic, enderlin (passes closed doors and may phase through walls), mother (breaks closed doors instead of moving), and cyborg (disguised as a crew member on the map and may carry a keycard to open doors). Intruders attack a living player in their room if present, otherwise move toward the highest-noise room or nearest living player; noise decays by one each round and only charted rooms reveal intruders and noise. The .38 revolver is a reloadable placeholder and cannot fire yet.
Prefer clear, direct play; explain any suspected bug in your final post-game report, not in your action.
Respond with ONLY one JSON object (no markdown, no prose outside JSON):
{"action_id":"<id from legal actions>","reason":"<short reason>"}`;

export function buildTurnMessages(obs: Observation, history: AgentHistoryEntry[]): ChatMessage[] {
  return [
    { role: "system", content: TURN_SYSTEM_PROMPT },
    {
      role: "user",
      content: `${formatObservationForPrompt(obs, history)}\n\nChoose one legal action_id and respond with ONLY the JSON object {"action_id":"...","reason":"..."}.`,
    },
  ];
}

export function buildInvalidActionFeedback(
  errorMessage: string,
  legalActions: LegalAction[],
): string {
  const ids = legalActions.map((action) => action.id).join(", ");
  return `Your previous response was not a valid action: ${errorMessage}. Respond with ONLY the JSON object {"action_id":"<one of: ${ids}>","reason":"<short reason>"} using an action_id from the legal list.`;
}

export function parseActionChoice(content: string, legalActions: LegalAction[]): AgentActionChoice {
  const object = extractJsonObject(content);
  const actionId = typeof object.action_id === "string" ? object.action_id.trim() : "";
  if (!actionId) {
    throw new Error("missing string field action_id");
  }
  if (!legalActions.some((action) => action.id === actionId)) {
    throw new Error(
      `action_id "${actionId}" is not in legal_actions (${legalActions.map((action) => action.id).join(", ") || "none"})`,
    );
  }
  const reason = typeof object.reason === "string" ? object.reason.trim().slice(0, 500) : "";
  return { action_id: actionId, reason };
}

const REPORT_SYSTEM_PROMPT = `The Rune playthrough has ended. All hidden roles and results are now revealed in the final observation.
Review your experience as a player and report concrete issues you observed during THIS playthrough. Do not invent code details; base reports on what you saw in observations, actions, rules, and results.
Focus on:
- rules or state bugs (wrong outcomes, impossible actions, inconsistent state, crashes/errors)
- unclear or misleading game rules/objectives/prompts/UI-facing text
- placeholder or unbalanced mechanics that made the playthrough confusing
- anything you would fix to make the game playable and fun
Include round numbers and expected vs actual behavior when possible. It is fine to report zero bugs; report confusions and suggestions separately.
Respond with ONLY one JSON object (no markdown, no prose outside JSON):
{"summary":"short playthrough summary","bugs":[{"title":"...","severity":"low|medium|high","area":"rules|objective|items|balance|other","round":1,"expected":"...","actual":"...","repro":"...","confidence":"low|medium|high"}],"confusions":["..."],"suggestions":["..."]}`;

export function buildReportMessages(obs: Observation, history: AgentHistoryEntry[]): ChatMessage[] {
  const results = (obs.results ?? [])
    .map(
      (result) =>
        `P${result.seat} ${result.username} "${result.character_name}": ${result.alive ? "ALIVE" : "DEAD"}; role=${result.role.label} (${result.role.objective}); objective_complete=${result.objective_complete}; winner=${result.winner}`,
    )
    .join("\n");
  const recentActions = history
    .slice(-24)
    .map(
      (entry) =>
        `Round ${entry.round}: ${entry.action_id} (${entry.label})${entry.reason ? ` — ${entry.reason}` : ""}${entry.outcome ? ` [${entry.outcome}]` : ""}`,
    )
    .join("\n");
  const user = [
    "FINAL GAME OBSERVATION:",
    formatObservationForPrompt(obs, []),
    `End reason: ${obs.room.end_reason ?? "(none)"}`,
    `Your action history:\n${recentActions || "(none)"}`,
    `Revealed results:\n${results || "(no results)"}`,
    "",
    'Write your post-game report as ONLY the JSON object {"summary":"...","bugs":[...],"confusions":[...],"suggestions":[...]}.',
  ].join("\n\n");
  return [
    { role: "system", content: REPORT_SYSTEM_PROMPT },
    { role: "user", content: user },
  ];
}

function normalizedSeverity(value: unknown): "low" | "medium" | "high" {
  return value === "low" || value === "high" ? value : "medium";
}

function normalizedConfidence(value: unknown): "low" | "medium" | "high" {
  return value === "low" || value === "high" ? value : "medium";
}

function textField(value: unknown, maxLength: number): string {
  return typeof value === "string" ? value.trim().slice(0, maxLength) : "";
}

function stringList(value: unknown, maxItems: number, maxLength: number): string[] {
  if (!Array.isArray(value)) return [];
  return value
    .map((item) => textField(item, maxLength))
    .filter((item) => item.length > 0)
    .slice(0, maxItems);
}

function parseRound(value: unknown): number | null {
  if (typeof value === "number" && Number.isFinite(value) && value >= 1) {
    return Math.trunc(value);
  }
  if (typeof value === "string" && /^\d+$/.test(value.trim())) {
    const parsed = Number.parseInt(value.trim(), 10);
    return parsed >= 1 ? parsed : null;
  }
  return null;
}

export function parseAgentReport(content: string): AgentReport {
  const object = extractJsonObject(content);
  const bugs: AgentBug[] = [];
  if (Array.isArray(object.bugs)) {
    for (const raw of object.bugs) {
      if (!raw || typeof raw !== "object") continue;
      const item = raw as Record<string, unknown>;
      const title = textField(item.title, 200);
      const expected = textField(item.expected, 1000);
      const actual = textField(item.actual, 1000);
      const repro = textField(item.repro, 1000);
      if (!title && !expected && !actual && !repro) continue;
      bugs.push({
        title: title || actual.slice(0, 80) || "Untitled issue",
        severity: normalizedSeverity(item.severity),
        area: textField(item.area, 60) || "other",
        round: parseRound(item.round),
        expected,
        actual,
        repro,
        confidence: normalizedConfidence(item.confidence),
      });
      if (bugs.length >= 8) break;
    }
  }
  const report: AgentReport = {
    summary: textField(object.summary, 2000),
    bugs,
    confusions: stringList(object.confusions, 8, 500),
    suggestions: stringList(object.suggestions, 8, 500),
  };
  if (
    report.summary === "" &&
    report.bugs.length === 0 &&
    report.confusions.length === 0 &&
    report.suggestions.length === 0
  ) {
    throw new Error("report must include summary, bugs, confusions, or suggestions");
  }
  return report;
}
