import { describe, expect, test } from "bun:test";
import { checkObservationInvariants, reconcileResolvedActionOutcomes } from "./harness";
import { parseSetCookieHeader } from "./http";
import { extractJsonObject } from "./llm";
import {
  buildInvalidActionFeedback,
  buildTurnMessages,
  parseActionChoice,
  parseAgentReport,
} from "./prompts";
import { renderMarkdownReport } from "./report";
import type { LegalAction, Observation, PlaytestReport } from "./types";

const waitAction: LegalAction = {
  id: "wait",
  kind: "wait",
  label: "Wait",
  request: { action: "wait" },
};

function makeObservation(overrides: Partial<Observation> = {}): Observation {
  const base: Observation = {
    schema_version: 1,
    room: {
      code: "ABCDEF",
      status: "active",
      round: 1,
      max_rounds: 20,
      revision: 5,
      host_seat: 1,
      charted_rooms: 1,
      total_rooms: 169,
      width: 13,
      length: 13,
      log: ["Round 1 begins."],
    },
    viewer: {
      seat: 1,
      username: "agent-1",
      character_name: "Eli Rane",
      alive: true,
      health: 90,
      stamina: 80,
      strength: 0.95,
      position: { x: 0, y: 0, coordinate: "A13" },
      locked: false,
      is_host: true,
      role: { kind: "survive", label: "Survive the expedition", objective: "Stay alive." },
      inventory: [],
      found_keycard: false,
      intruders_killed: 0,
      legal_actions: [waitAction],
    },
    crew: [
      {
        seat: 1,
        username: "agent-1",
        character_name: "Eli Rane",
        alive: true,
        health: 90,
        position: { x: 0, y: 0, coordinate: "A13" },
        locked: false,
        is_host: true,
        is_viewer: true,
      },
    ],
    current_room: {
      position: { x: 0, y: 0, coordinate: "A13" },
      walls: {
        north: { type: "indestructible", passable: false, door: false, destructible: false, open: false, broken: false },
        south: { type: "indestructible", passable: false, door: false, destructible: false, open: false, broken: false },
        east: { type: "empty", passable: true, door: false, destructible: false, open: false, broken: false },
        west: { type: "indestructible", passable: false, door: false, destructible: false, open: false, broken: false },
      },
      items: [],
      noise: 0,
      intruders: [],
    },
    visible_intruders: [],
    visible_noise: [],
    legal_actions: [waitAction],
    host_actions: [{ id: "resolve", label: "Resolve waiting crew" }],
    armed_charges: [],
  };
  return { ...base, ...overrides };
}

describe("llm JSON extraction", () => {
  test("parses fenced JSON and prose containing braces", () => {
    expect(extractJsonObject('```json\n{"action_id":"wait","reason":"stay"}\n```')).toEqual({
      action_id: "wait",
      reason: "stay",
    });
    expect(
      extractJsonObject('Thinking {not json} then answer: {"action_id":"wait","reason":"brace } inside"} done'),
    ).toEqual({ action_id: "wait", reason: "brace } inside" });
  });

  test("rejects responses without a JSON object", () => {
    expect(() => extractJsonObject("wait please")).toThrow();
  });
});

describe("item and wall prompt formatting", () => {
  test("includes item descriptions, door state, reload counts, and armed charges", () => {
    const base = makeObservation();
    const observation: Observation = {
      ...base,
      viewer: {
        ...base.viewer,
        inventory: [
          {
            type: "bandage",
            name: "Bandage",
            description: "Bandage: heals 17 health; can heal a living teammate in the same room.",
            power: 17,
          },
          {
            type: "keycard",
            name: "Key card",
            description: "Key card: opens or closes an unbroken adjacent door (2 uses remaining).",
            uses: 2,
          },
          {
            type: "revolver_38",
            name: ".38 revolver",
            description: ".38 revolver (loaded 2/6): uses .38 special ammunition.",
            loaded: 2,
            capacity: 6,
          },
        ],
      },
      current_room: {
        ...base.current_room,
        walls: {
          ...base.current_room.walls,
          west: {
            type: "door",
            passable: false,
            door: true,
            destructible: false,
            open: false,
            broken: false,
          },
        },
      },
      armed_charges: [
        {
          position: { x: 0, y: 0, coordinate: "A13" },
          direction: "east",
          damage: 23,
          explodes_round: 2,
          owner_seat: 1,
        },
      ],
    };
    const messages = buildTurnMessages(observation, []);
    expect(messages[1].content).toContain("Bandage: heals 17 health");
    expect(messages[1].content).toContain("power 17");
    expect(messages[1].content).toContain("2 uses");
    expect(messages[1].content).toContain("loaded 2/6");
    expect(messages[1].content).toContain("door closed [blocked]");
    expect(messages[1].content).toContain("Armed charges");
    expect(messages[1].content).toContain("23 damage, explodes round 2");
  });
});

describe("finished state and action outcome prompts", () => {
  test("finished observation does not claim the viewer is not locked in", () => {
    const base = makeObservation();
    const finished: Observation = {
      ...base,
      room: { ...base.room, status: "finished", round: 20, end_reason: "The round limit was reached." },
      viewer: {
        ...base.viewer,
        locked: false,
        last_action_outcome: "Waited.",
        last_action_round: 20,
        legal_actions: [],
      },
      legal_actions: [],
    };
    const messages = buildTurnMessages(finished, []);
    const prompt = messages[1].content;
    expect(prompt).toContain("The game is finished; no further actions can be locked.");
    expect(prompt).not.toContain("not locked in yet");
    expect(prompt).toContain("Your last resolved action result (round 20): Waited.");
    expect(prompt).toContain("Legal actions available:");
  });

  test("active observation explains action outcomes and rules", () => {
    const base = makeObservation();
    const observation: Observation = {
      ...base,
      viewer: {
        ...base.viewer,
        last_action_outcome: "Failed to pick up .38 special: it was already taken or is no longer in the room.",
        last_action_round: 1,
      },
    };
    const messages = buildTurnMessages(observation, []);
    expect(messages[1].content).toContain("Your last resolved action result (round 1): Failed to pick up .38 special");
    expect(messages[0].content).toContain("players cannot directly attack each other");
    expect(messages[0].content).toContain("Only one living player can take a contested room item");
    expect(messages[0].content).toContain("All moves resolve simultaneously");
  });
});

describe("action outcome reconciliation", () => {
  test("updates pending history entries with resolved outcomes", () => {
    const base = makeObservation();
    const history = [
      {
        round: 1,
        lock_round: 1,
        action_id: "pickup:ammo_38",
        label: "Pick up .38 special",
        reason: "grab ammo",
        submitted: true,
        outcome: "locked for round 1",
      },
    ];
    const players = [{ seat: 1, history }];
    const roundTwo: Observation = {
      ...base,
      room: { ...base.room, round: 2 },
      viewer: {
        ...base.viewer,
        last_action_outcome: "Failed to pick up .38 special: it was already taken or is no longer in the room.",
        last_action_round: 1,
      },
    };
    reconcileResolvedActionOutcomes(players, [roundTwo]);
    expect(history[0].outcome).toBe("Failed to pick up .38 special: it was already taken or is no longer in the room.");
  });

  test("does not mark unresolved actions or reuse stale outcomes", () => {
    const base = makeObservation();
    const history = [
      {
        round: 2,
        lock_round: 2,
        action_id: "wait",
        label: "Wait",
        reason: "hold",
        submitted: true,
        outcome: "locked for round 2",
      },
    ];
    const players = [{ seat: 1, history }];
    const stillRoundTwo: Observation = {
      ...base,
      room: { ...base.room, round: 2, status: "active" },
      viewer: {
        ...base.viewer,
        locked: true,
        last_action_outcome: "Moved east to (1, 0).",
        last_action_round: 1,
      },
    };
    reconcileResolvedActionOutcomes(players, [stillRoundTwo]);
    expect(history[0].outcome).toBe("locked for round 2");

    const hostFinished: Observation = {
      ...base,
      room: { ...base.room, round: 2, status: "finished" },
      viewer: { ...base.viewer, last_action_outcome: "Moved east to (1, 0).", last_action_round: 1 },
    };
    reconcileResolvedActionOutcomes(players, [hostFinished]);
    expect(history[0].outcome).toBe("not resolved: game finished in round 2");
  });
});

describe("action parsing", () => {
  test("accepts a legal action id", () => {
    expect(parseActionChoice('{"action_id":"wait","reason":"hold position"}', [waitAction])).toEqual({
      action_id: "wait",
      reason: "hold position",
    });
  });

  test("rejects unknown action ids", () => {
    expect(() => parseActionChoice('{"action_id":"attack:nobody"}', [waitAction])).toThrow(
      /not in legal_actions/,
    );
  });

  test("builds turn prompt with hidden role, legal actions, and JSON instruction", () => {
    const messages = buildTurnMessages(makeObservation(), []);
    expect(messages).toHaveLength(2);
    expect(messages[0].content).toContain("ONLY one JSON object");
    expect(messages[1].content).toContain("Survive the expedition");
    expect(messages[1].content).toContain("wait: Wait");
    expect(messages[1].content).toContain("Walls: N: indestructible");
  });

  test("invalid action feedback lists valid ids", () => {
    expect(buildInvalidActionFeedback("bad", [waitAction])).toContain("wait");
  });
});

describe("agent report parsing", () => {
  test("normalizes bug fields and limits lists", () => {
    const report = parseAgentReport(
      JSON.stringify({
        summary: "Short game",
        bugs: [
          { title: "Stuck", severity: "huge", area: "rules", round: "3", expected: "a", actual: "b", confidence: "certain" },
          { title: "" },
        ],
        confusions: ["What is noise?", 5],
        suggestions: ["Add tooltip"],
      }),
    );
    expect(report.summary).toBe("Short game");
    expect(report.bugs).toHaveLength(1);
    expect(report.bugs[0]).toMatchObject({
      title: "Stuck",
      severity: "medium",
      round: 3,
      confidence: "medium",
    });
    expect(report.confusions).toEqual(["What is noise?"]);
    expect(report.suggestions).toEqual(["Add tooltip"]);
  });

  test("rejects an empty report object", () => {
    expect(() => parseAgentReport("{}")).toThrow(/must include summary/);
  });
});

describe("http cookie parsing", () => {
  test("extracts first cookie pair from Set-Cookie", () => {
    expect(parseSetCookieHeader("session_id=abc123; Path=/; HttpOnly; SameSite=Lax")).toEqual({
      name: "session_id",
      value: "abc123",
    });
    expect(parseSetCookieHeader("not-a-cookie")).toBeNull();
  });
});

describe("observation invariants", () => {
  test("accepts a valid active observation and detects locked actions", () => {
    expect(checkObservationInvariants(makeObservation(), undefined)).toEqual([]);
    const lockedObservation = makeObservation({
      viewer: { ...makeObservation().viewer, locked: true },
    });
    const lockedAnomalies = checkObservationInvariants(lockedObservation, undefined);
    expect(lockedAnomalies.map((entry) => entry.kind)).toContain("unexpected_legal_actions");
  });

  test("detects player-target attack actions", () => {
    const attack: LegalAction = {
      id: "attack:player:2",
      kind: "attack",
      label: "Attack player 2",
      request: { action: "attack", target_kind: "player", target_id: "p2" },
    };
    const observation = makeObservation({
      viewer: { ...makeObservation().viewer, legal_actions: [waitAction, attack] },
      legal_actions: [waitAction, attack],
    });
    expect(checkObservationInvariants(observation, undefined).map((a) => a.kind)).toContain(
      "player_attack_legal",
    );
  });

  test("detects round regression and early result leaks", () => {
    const previous = { status: "active", round: 3, revision: 9 };
    const observation = makeObservation({
      results: [
        {
          seat: 1,
          username: "agent-1",
          character_name: "Eli Rane",
          alive: true,
          role: { kind: "survive", label: "Survive", objective: "Stay alive." },
          objective_complete: true,
          winner: true,
        },
      ],
    });
    const kinds = checkObservationInvariants(observation, previous).map((a) => a.kind);
    expect(kinds).toContain("round_regression");
    expect(kinds).toContain("revision_regression");
    expect(kinds).toContain("early_results_leak");
  });
});

describe("markdown report", () => {
  test("renders results, agent bugs, anomalies, and timeline", () => {
    const report: PlaytestReport = {
      schema_version: 1,
      timestamp_utc: "2026-01-01T00:00:00.000Z",
      seed: "1",
      commit: "abc",
      base_url: "http://127.0.0.1:19779",
      llm_base_url: "http://127.0.0.1:9292/v1",
      model: "tiny-model",
      players: 1,
      duration_ms: 1000,
      final_status: "finished",
      end_reason: "The round limit was reached.",
      rounds_played: 20,
      winners: ["agent-1"],
      results: [
        {
          seat: 1,
          username: "agent-1",
          character_name: "Eli Rane",
          alive: true,
          role: { kind: "survive", label: "Survive the expedition", objective: "Stay alive." },
          objective_complete: true,
          winner: true,
        },
      ],
      timeline: [
        {
          step: 1,
          start_round: 1,
          seat: 1,
          username: "agent-1",
          action_id: "wait",
          label: "Wait",
          reason: "test",
          response_status: 200,
        },
      ],
      anomalies: [{ kind: "sample", message: "no issue" }],
      agents: [
        {
          seat: 1,
          username: "agent-1",
          character_name: "Eli Rane",
          report: {
            summary: "Good game",
            bugs: [
              {
                title: "Example bug",
                severity: "medium",
                area: "rules",
                round: 2,
                expected: "x",
                actual: "y",
                repro: "do z",
                confidence: "high",
              },
            ],
            confusions: ["w"],
            suggestions: ["v"],
          },
        },
      ],
    };
    const markdown = renderMarkdownReport(report);
    expect(markdown).toContain("# Rune AI Playtest Report");
    expect(markdown).toContain("Example bug");
    expect(markdown).toContain("Survive the expedition");
    expect(markdown).toContain("| 1 | 1 | P1 agent-1 | wait (Wait)");
  });
});
