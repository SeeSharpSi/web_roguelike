import { appendFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { GameClient, HttpError } from "./http";
import {
  chatCompletion,
  isFatalLlmError,
  type ChatMessage,
  type LlmConfig,
} from "./llm";
import {
  buildInvalidActionFeedback,
  buildReportMessages,
  buildTurnMessages,
  parseActionChoice,
  parseAgentReport,
} from "./prompts";
import { renderMarkdownReport } from "./report";
import type {
  ActionTimelineEntry,
  AgentActionChoice,
  AgentHistoryEntry,
  AgentReportRecord,
  HarnessAnomaly,
  LegalAction,
  Observation,
  PlaytestOptions,
  PlaytestReport,
  ResultInfo,
} from "./types";

interface PreviousObservation {
  status: string;
  round: number;
  revision: number;
}

interface AgentPlayer {
  seat: number;
  username: string;
  client: GameClient;
  sessionId: string;
  history: AgentHistoryEntry[];
}

interface ChosenAction {
  player: AgentPlayer;
  observation: Observation;
  choice: AgentActionChoice;
  legalAction: LegalAction;
}

export function checkObservationInvariants(
  observation: Observation,
  previous: PreviousObservation | undefined,
): HarnessAnomaly[] {
  const anomalies: HarnessAnomaly[] = [];
  const push = (kind: string, message: string, details?: string) => {
    anomalies.push({ kind, message, details });
  };
  const status = observation.room.status;
  const viewer = observation.viewer;

  if (observation.schema_version !== 1) {
    push("schema_version", `unexpected schema_version ${observation.schema_version}`);
  }
  if (!["lobby", "active", "finished"].includes(status)) {
    push("invalid_status", `unexpected room status "${status}"`);
  }
  if (observation.crew.length === 0) {
    push("empty_crew", "crew list is empty");
  }
  const seats = new Set<number>();
  let viewerMatches = 0;
  let hostMatches = 0;
  for (const member of observation.crew) {
    if (seats.has(member.seat)) {
      push("duplicate_seat", `seat ${member.seat} appears more than once in crew`);
    }
    seats.add(member.seat);
    if (member.is_viewer) {
      viewerMatches++;
      if (member.seat !== viewer.seat) {
        push("viewer_mismatch", `viewer seat ${viewer.seat} does not match crew viewer P${member.seat}`);
      }
    }
    if (member.is_host) hostMatches++;
  }
  if (viewerMatches !== 1) {
    push("viewer_count", `expected exactly one viewer crew member, found ${viewerMatches}`);
  }
  if (hostMatches !== 1) {
    push("host_count", `expected exactly one host crew member, found ${hostMatches}`);
  }
  if (viewer.is_host !== (observation.crew.some((member) => member.is_viewer && member.is_host))) {
    push("host_mismatch", "viewer is_host does not match crew host flags");
  }
  if (observation.crew.some((member) => member.is_host) && !observation.crew.some((member) => member.is_host && member.seat === observation.room.host_seat)) {
    push("host_seat_mismatch", "room.host_seat does not identify the crew host");
  }

  if (viewer.health < 0) push("negative_health", `viewer health is ${viewer.health}`);
  if (!viewer.alive && viewer.legal_actions.length > 0) {
    push("dead_legal_actions", "dead viewer has legal actions");
  }
  if (viewer.inventory.length > 6) {
    push("inventory_cap", `viewer inventory has ${viewer.inventory.length} items (max 6)`);
  }
  if (observation.current_room.items.length > 6) {
    push("room_item_cap", `current room has ${observation.current_room.items.length} items (max 6)`);
  }
  if (status === "active" && viewer.alive && !viewer.role) {
    push("missing_active_role", "active player has no hidden role/objective");
  }
  if (status !== "finished" && observation.results && observation.results.length > 0) {
    push("early_results_leak", "results exposed before Finished");
  }
  if (status === "finished" && (!observation.results || observation.results.length === 0)) {
    push("missing_results", "Finished observation has no revealed results");
  }

  if (status !== "active" || !viewer.alive || viewer.locked) {
    if (observation.legal_actions.length > 0) {
      push(
        "unexpected_legal_actions",
        `legal actions present while status=${status}, alive=${viewer.alive}, locked=${viewer.locked}`,
      );
    }
  } else {
    if (observation.legal_actions.length === 0) {
      push("no_legal_actions", "living unlocked player has no legal actions during active round");
    }
    if (!observation.legal_actions.some((action) => action.id === "wait" && action.kind === "wait")) {
      push("missing_wait", "living unlocked player has no wait action");
    }
  }
  const seenIds = new Set<string>();
  for (const action of observation.legal_actions) {
    if (!action.id) push("empty_action_id", "legal action has empty id");
    if (seenIds.has(action.id)) push("duplicate_action_id", `duplicate legal action id ${action.id}`);
    seenIds.add(action.id);
    if (action.kind === "attack" && action.request.target_kind !== "intruder") {
      push("player_attack_legal", `attack action ${action.id} has target_kind ${action.request.target_kind}`);
    }
    if (action.request.action === undefined || action.request.action === "") {
      push("action_missing_request", `legal action ${action.id} has no request.action`);
    }
  }
  if (!viewer.is_host && observation.host_actions.length > 0) {
    push("non_host_actions", "non-host viewer has host actions");
  }

  if (previous) {
    if (observation.room.round < previous.round) {
      push("round_regression", `round went from ${previous.round} to ${observation.room.round}`);
    }
    if (observation.room.revision < previous.revision) {
      push(
        "revision_regression",
        `revision went from ${previous.revision} to ${observation.room.revision}`,
      );
    }
    const allowedTransition =
      status === previous.status ||
      (previous.status === "lobby" && status === "active") ||
      (previous.status === "active" && status === "finished");
    if (!allowedTransition) {
      push("status_transition", `status went from ${previous.status} to ${status}`);
    }
    if (previous.status === "finished" && status !== "finished") {
      push("finished_regression", `status left finished for ${status}`);
    }
  }
  return anomalies;
}

export function reconcileResolvedActionOutcomes(
  players: Array<{ seat: number; history: AgentHistoryEntry[] }>,
  observations: Observation[],
): void {
  for (const observation of observations) {
    const player = players.find((candidate) => candidate.seat === observation.viewer.seat);
    if (!player) continue;
    for (let index = player.history.length - 1; index >= 0; index--) {
      const entry = player.history[index];
      if (!entry.submitted || !entry.outcome?.startsWith("locked for round ")) {
        continue;
      }
      const resolved =
        observation.room.round > entry.round || observation.room.status === "finished";
      if (!resolved) break;
      const outcome =
        observation.viewer.last_action_outcome && observation.viewer.last_action_round === entry.round
          ? observation.viewer.last_action_outcome
          : observation.room.status === "finished"
            ? `not resolved: game finished in round ${entry.round}`
            : `resolved in round ${entry.round}`;
      entry.outcome = outcome;
      break;
    }
  }
}

function limitErrorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function httpErrorInfo(error: unknown): { status?: number; code?: string } {
  if (error instanceof HttpError) {
    return { status: error.status, code: error.code };
  }
  return {};
}

export async function mapWithConcurrency<T, R>(
  items: T[],
  limit: number,
  worker: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  const results = new Array<R>(items.length);
  let nextIndex = 0;
  const workerCount = Math.max(1, Math.min(limit, items.length));
  const workers = Array.from({ length: workerCount }, async () => {
    while (true) {
      const index = nextIndex++;
      if (index >= items.length) return;
      results[index] = await worker(items[index], index);
    }
  });
  await Promise.all(workers);
  return results;
}

function usernameFor(seat: number): string {
  return `agent-${seat}`;
}

function asLlmConfig(options: PlaytestOptions, maxTokens: number): LlmConfig {
  return {
    baseUrl: options.llmBaseUrl,
    model: options.model,
    reasoningEffort: options.reasoningEffort,
    apiKey: options.apiKey,
    timeoutMs: options.agentTimeoutMs,
    retries: options.llmRetries,
    temperature: options.temperature,
    maxTokens: maxTokens ?? options.maxTokens,
  };
}

function timelineResponseLabel(status: number | undefined, error: string | undefined): string {
  if (error) return `error: ${error}`;
  if (status !== undefined) return `HTTP ${status}`;
  return "no response";
}

export async function runPlaytest(options: PlaytestOptions): Promise<{ report: PlaytestReport; reportDir: string }> {
  const startedAt = Date.now();
  mkdirSync(options.reportDir, { recursive: true });
  const transcriptPath = join(options.reportDir, "transcript.jsonl");
  const observationsPath = join(options.reportDir, "observations.jsonl");
  writeFileSync(transcriptPath, "");
  writeFileSync(observationsPath, "");

  const anomalies: HarnessAnomaly[] = [];
  const anomalyKeys = new Set<string>();
  const addAnomaly = (anomaly: HarnessAnomaly) => {
    const key = `${anomaly.kind}|${anomaly.seat ?? ""}|${anomaly.round ?? ""}|${anomaly.message}`;
    if (anomalyKeys.has(key) || anomalies.length >= 200) return;
    anomalyKeys.add(key);
    anomalies.push(anomaly);
  };

  const record = (event: Record<string, unknown>) => {
    appendFileSync(
      transcriptPath,
      `${JSON.stringify({ timestamp: new Date().toISOString(), ...event })}\n`,
    );
  };
  const recordObservations = (step: number, observations: Observation[]) => {
    for (const observation of observations) {
      appendFileSync(
        observationsPath,
        `${JSON.stringify({
          timestamp: new Date().toISOString(),
          step,
          seat: observation.viewer.seat,
          username: observation.viewer.username,
          observation,
        })}\n`,
      );
    }
  };
  const progress = (message: string) => {
    if (options.verbose) {
      process.stderr.write(`[playtest] ${message}\n`);
    }
  };

  const previousBySeat = new Map<number, PreviousObservation>();
  const checkAndTrack = (step: number, observations: Observation[]) => {
    for (const observation of observations) {
      const seat = observation.viewer.seat;
      const invariantAnomalies = checkObservationInvariants(
        observation,
        previousBySeat.get(seat),
      );
      for (const anomaly of invariantAnomalies) {
        addAnomaly({
          ...anomaly,
          round: observation.room.round,
          seat,
          details: `step ${step}, revision ${observation.room.revision}`,
        });
        record({
          type: "harness_anomaly",
          step,
          seat,
          username: observation.viewer.username,
          anomaly,
        });
      }
      previousBySeat.set(seat, {
        status: observation.room.status,
        round: observation.room.round,
        revision: observation.room.revision,
      });
    }
  };

  let roomCode = "";
  const players: AgentPlayer[] = [];
  const timeline: ActionTimelineEntry[] = [];
  let finalObservations: Observation[] = [];

  try {
    progress(`creating room for ${options.players} agents at ${options.baseUrl}`);
    const hostClient = new GameClient(options.baseUrl);
    const hostObservation = await hostClient.createRoom(usernameFor(1));
    roomCode = hostObservation.room.code;
    record({
      type: "setup",
      step: "setup",
      action: "create_room",
      seat: hostObservation.viewer.seat,
      username: hostObservation.viewer.username,
      room_code: roomCode,
    });
    const runSessionPrefix = `rune-${Date.now()}`;
    players.push({
      seat: hostObservation.viewer.seat,
      username: hostObservation.viewer.username,
      client: hostClient,
      sessionId: `${runSessionPrefix}-p${hostObservation.viewer.seat}`,
      history: [],
    });

    for (let index = 2; index <= options.players; index++) {
      const username = usernameFor(index);
      const client = new GameClient(options.baseUrl);
      const observation = await client.joinRoom(roomCode, username);
      record({
        type: "setup",
        step: "setup",
        action: "join_room",
        seat: observation.viewer.seat,
        username: observation.viewer.username,
        room_code: roomCode,
      });
      players.push({
        seat: observation.viewer.seat,
        username: observation.viewer.username,
        client,
        sessionId: `${runSessionPrefix}-p${observation.viewer.seat}`,
        history: [],
      });
    }
    progress(`room ${roomCode} has ${players.length} players`);

    const startObservation = await hostClient.start(roomCode);
    record({
      type: "host_action",
      step: "setup",
      action: "start",
      seat: startObservation.viewer.seat,
      status: startObservation.room.status,
      round: startObservation.room.round,
      revision: startObservation.room.revision,
    });
    progress(`started game at round ${startObservation.room.round}`);

    const llmConfig = asLlmConfig(options, options.maxTokens);
    const reportLlmConfig = asLlmConfig(options, options.reportMaxTokens);

    const forceFinishIfNeeded = async (reason: string) => {
      addAnomaly({
        kind: "playtest_stopped_before_finish",
        message: reason,
      });
      record({ type: "harness_anomaly", step: "loop", anomaly: { kind: "playtest_stopped_before_finish", message: reason } });
      try {
        const hostObservation = await hostClient.observation(roomCode);
        if (hostObservation.room.status === "lobby") {
          await hostClient.start(roomCode);
        }
        if (hostObservation.room.status !== "finished") {
          const finished = await hostClient.finish(roomCode);
          record({
            type: "host_action",
            step: "loop",
            action: "finish",
            seat: finished.viewer.seat,
            status: finished.room.status,
            round: finished.room.round,
            revision: finished.room.revision,
          });
        }
      } catch (error) {
        addAnomaly({
          kind: "host_finish_failed",
          message: limitErrorText(error),
        });
      }
    };

    let iterations = 0;
    let stalledIterations = 0;
    while (iterations < options.maxTurns) {
      iterations++;
      const observations = await Promise.all(
        players.map((player) => player.client.observation(roomCode)),
      );
      recordObservations(iterations, observations);
      checkAndTrack(iterations, observations);
      reconcileResolvedActionOutcomes(players, observations);

      if (observations.some((observation) => observation.room.status === "finished")) {
        finalObservations = observations;
        break;
      }

      if (observations.some((observation) => observation.room.status === "lobby")) {
        addAnomaly({
          kind: "unexpected_lobby_after_start",
          message: "a player still sees lobby after host start",
        });
        try {
          await hostClient.start(roomCode);
        } catch (error) {
          addAnomaly({ kind: "host_start_failed", message: limitErrorText(error) });
          await forceFinishIfNeeded("game remained in lobby");
          finalObservations = await Promise.all(
            players.map((player) => player.client.observation(roomCode)),
          );
          break;
        }
        continue;
      }

      const candidates: Array<{ player: AgentPlayer; observation: Observation }> = [];
      for (let index = 0; index < players.length; index++) {
        const player = players[index];
        const observation = observations[index];
        if (
          observation.room.status === "active" &&
          observation.viewer.alive &&
          !observation.viewer.locked &&
          observation.legal_actions.length > 0
        ) {
          candidates.push({ player, observation });
        }
      }

      if (candidates.length === 0) {
        stalledIterations++;
        if (stalledIterations >= 2) {
          addAnomaly({
            kind: "round_stalled",
            message: "active game had no unlocked living player with legal actions",
          });
          try {
            const resolved = await hostClient.resolve(roomCode);
            record({
              type: "host_action",
              step: iterations,
              action: "resolve",
              seat: resolved.viewer.seat,
              status: resolved.room.status,
              round: resolved.room.round,
              revision: resolved.room.revision,
            });
            stalledIterations = 0;
            continue;
          } catch (error) {
            addAnomaly({ kind: "host_resolve_failed", message: limitErrorText(error) });
            await forceFinishIfNeeded("active round stalled");
            finalObservations = await Promise.all(
              players.map((player) => player.client.observation(roomCode)),
            );
            break;
          }
        }
        continue;
      }
      stalledIterations = 0;
      progress(
        `round ${observations[0].room.round}: asking ${candidates.length} agent(s) for actions`,
      );

      const chosen = await mapWithConcurrency(
        candidates,
        options.agentConcurrency,
        async ({ player, observation }) => {
          const messages: ChatMessage[] = buildTurnMessages(observation, player.history);
          const legalActions = observation.legal_actions;
          let lastError = "";
          for (let attempt = 0; attempt <= options.agentRetries; attempt++) {
            let content = "";
            try {
              content = await chatCompletion(llmConfig, messages, { sessionId: player.sessionId });
              record({
                type: "llm_turn",
                step: iterations,
                round: observation.room.round,
                seat: player.seat,
                username: player.username,
                attempt,
                content,
              });
              const choice = parseActionChoice(content, legalActions);
              const legalAction = legalActions.find((action) => action.id === choice.action_id);
              if (!legalAction) {
                throw new Error(`action_id "${choice.action_id}" was not found in legal_actions`);
              }
              return { player, observation, choice, legalAction };
            } catch (error) {
              if (isFatalLlmError(error)) {
                throw error;
              }
              lastError = limitErrorText(error);
              record({
                type: "llm_turn_error",
                step: iterations,
                round: observation.room.round,
                seat: player.seat,
                username: player.username,
                attempt,
                error: lastError,
                content,
              });
              if (attempt < options.agentRetries) {
                if (content) {
                  messages.push(
                    { role: "assistant", content },
                    {
                      role: "user",
                      content: buildInvalidActionFeedback(lastError, legalActions),
                    },
                  );
                } else {
                  messages.push({
                    role: "user",
                    content: buildInvalidActionFeedback(lastError, legalActions),
                  });
                }
              }
            }
          }
          const fallback =
            legalActions.find((action) => action.id === "wait") ?? legalActions[0];
          addAnomaly({
            kind: "agent_fallback",
            message: `agent ${player.username} fell back to ${fallback.id} after invalid/failed responses`,
            round: observation.room.round,
            seat: player.seat,
            details: lastError,
          });
          record({
            type: "agent_fallback",
            step: iterations,
            round: observation.room.round,
            seat: player.seat,
            username: player.username,
            action_id: fallback.id,
            error: lastError,
          });
          return {
            player,
            observation,
            choice: { action_id: fallback.id, reason: `fallback: ${lastError}` },
            legalAction: fallback,
          } satisfies ChosenAction;
        },
      );

      const submissionResults = await Promise.all(
        chosen.map(async (item) => {
          let status: number | undefined;
          let errorMessage: string | undefined;
          let responseObservation: Observation | undefined;
          try {
            responseObservation = await item.player.client.action(roomCode, {
              action_id: item.choice.action_id,
            });
            status = 200;
          } catch (error) {
            const info = httpErrorInfo(error);
            status = info.status;
            errorMessage = limitErrorText(error);
            addAnomaly({
              kind: "action_request_failed",
              message: `HTTP action ${item.choice.action_id} failed for ${item.player.username}`,
              round: item.observation.room.round,
              seat: item.player.seat,
              details: `status=${status ?? "?"} code=${info.code ?? "?"} error=${errorMessage}`,
            });
          }
          return { item, status, errorMessage, responseObservation };
        }),
      );

      for (const result of submissionResults) {
        const { item, status, errorMessage, responseObservation } = result;
        const resolved =
          responseObservation !== undefined &&
          (responseObservation.room.round > item.observation.room.round ||
            responseObservation.room.status === "finished");
        const outcome = errorMessage
          ? `error: ${errorMessage}`
          : resolved && responseObservation
            ? responseObservation.viewer.last_action_outcome &&
              responseObservation.viewer.last_action_round === item.observation.room.round
              ? responseObservation.viewer.last_action_outcome
              : `resolved in round ${item.observation.room.round}`
            : `locked for round ${item.observation.room.round}`;
        item.player.history.push({
          round: item.observation.room.round,
          lock_round: item.observation.room.round,
          action_id: item.choice.action_id,
          label: item.legalAction.label,
          reason: item.choice.reason,
          submitted: errorMessage === undefined,
          outcome,
        });
        if (item.player.history.length > 60) {
          item.player.history = item.player.history.slice(-60);
        }
        const timelineEntry: ActionTimelineEntry = {
          step: iterations,
          start_round: item.observation.room.round,
          seat: item.player.seat,
          username: item.player.username,
          action_id: item.choice.action_id,
          label: item.legalAction.label,
          reason: item.choice.reason,
          request: item.legalAction.request,
          response_status: status,
          response_error: errorMessage,
        };
        timeline.push(timelineEntry);
        record({
          type: "action_submitted",
          step: iterations,
          seat: item.player.seat,
          username: item.player.username,
          action_id: item.choice.action_id,
          label: item.legalAction.label,
          reason: item.choice.reason,
          response_status: status,
          response_error: errorMessage,
          response_room:
            responseObservation === undefined
              ? undefined
              : {
                  status: responseObservation.room.status,
                  round: responseObservation.room.round,
                  revision: responseObservation.room.revision,
                },
        });
      }
    }

    if (finalObservations.length === 0) {
      const current = await Promise.all(
        players.map((player) => player.client.observation(roomCode)),
      );
      if (!current.some((observation) => observation.room.status === "finished")) {
        await forceFinishIfNeeded(
          `playtest loop ended after ${iterations} iterations without a finished game`,
        );
        finalObservations = await Promise.all(
          players.map((player) => player.client.observation(roomCode)),
        );
      } else {
        finalObservations = current;
      }
      recordObservations(iterations, finalObservations);
      checkAndTrack(iterations, finalObservations);
    }

    reconcileResolvedActionOutcomes(players, finalObservations);
    const finalBySeat = new Map<number, Observation>();
    for (const observation of finalObservations) {
      finalBySeat.set(observation.viewer.seat, observation);
    }
    const results: ResultInfo[] = finalObservations.find((observation) => observation.results)?.results ?? [];
    const finalRoom = finalObservations[0]?.room;
    const agents: AgentReportRecord[] = [];

    progress("asking agents for post-game reports");
    const reportRecords = await mapWithConcurrency(
      players,
      options.agentConcurrency,
      async (player): Promise<AgentReportRecord> => {
        const finalObservation = finalBySeat.get(player.seat) ?? finalObservations[0];
        const messages = buildReportMessages(finalObservation, player.history);
        let lastError = "";
        let rawResponse = "";
        for (let attempt = 0; attempt <= options.agentRetries; attempt++) {
          let content = "";
          try {
            content = await chatCompletion(reportLlmConfig, messages, { sessionId: player.sessionId });
            rawResponse = content;
            record({
              type: "llm_report",
              step: "report",
              round: finalObservation.room.round,
              seat: player.seat,
              username: player.username,
              attempt,
              content,
            });
            const report = parseAgentReport(content);
            return {
              seat: player.seat,
              username: player.username,
              character_name: finalObservation.viewer.character_name,
              report,
            };
          } catch (error) {
            if (isFatalLlmError(error)) {
              lastError = limitErrorText(error);
              break;
            }
            lastError = limitErrorText(error);
            record({
              type: "llm_report_error",
              step: "report",
              round: finalObservation.room.round,
              seat: player.seat,
              username: player.username,
              attempt,
              error: lastError,
              content,
            });
            if (attempt < options.agentRetries) {
              if (content) {
                messages.push(
                  { role: "assistant", content },
                  {
                    role: "user",
                    content: `Your report response was invalid: ${lastError}. Respond with ONLY the JSON object {"summary":"...","bugs":[...],"confusions":[...],"suggestions":[...]}.`,
                  },
                );
              } else {
                messages.push({
                  role: "user",
                  content: `Previous request failed: ${lastError}. Respond with ONLY the JSON object {"summary":"...","bugs":[...],"confusions":[...],"suggestions":[...]}.`,
                });
              }
            }
          }
        }
        addAnomaly({
          kind: "agent_report_failed",
          message: `agent ${player.username} post-game report unavailable`,
          seat: player.seat,
          details: lastError,
        });
        return {
          seat: player.seat,
          username: player.username,
          character_name: finalObservation.viewer.character_name,
          report: null,
          error: lastError,
          raw_response: rawResponse ? rawResponse.slice(0, 4000) : undefined,
        };
      },
    );
    agents.push(...reportRecords);

    const report: PlaytestReport = {
      schema_version: 1,
      timestamp_utc: new Date().toISOString(),
      seed: options.seed,
      commit: options.commit,
      base_url: options.baseUrl,
      llm_base_url: options.llmBaseUrl,
      model: options.model,
      reasoning_effort: options.reasoningEffort || undefined,
      players: options.players,
      duration_ms: Date.now() - startedAt,
      final_status: finalRoom?.status ?? "unknown",
      end_reason: finalRoom?.end_reason ?? "",
      rounds_played: finalRoom?.round ?? 0,
      winners: results.filter((result) => result.winner).map((result) => result.username),
      results,
      timeline,
      anomalies,
      agents,
    };

    writeFileSync(join(options.reportDir, "report.json"), `${JSON.stringify(report, null, 2)}\n`);
    writeFileSync(join(options.reportDir, "report.md"), renderMarkdownReport(report));
    writeFileSync(
      join(options.reportDir, "final-observations.json"),
      `${JSON.stringify(finalObservations, null, 2)}\n`,
    );
    record({
      type: "playtest_complete",
      step: "done",
      final_status: report.final_status,
      rounds_played: report.rounds_played,
      anomalies: anomalies.length,
    });
    progress(`report written to ${options.reportDir}`);
    return { report, reportDir: options.reportDir };
  } catch (error) {
    record({
      type: "playtest_error",
      step: "error",
      error: limitErrorText(error),
    });
    try {
      writeFileSync(join(options.reportDir, "error.txt"), `${limitErrorText(error)}\n`);
    } catch {
      // Best effort only.
    }
    throw error;
  }
}

export function summarizeReport(report: PlaytestReport): string {
  const bugCount = report.agents.reduce(
    (total, agent) => total + (agent.report?.bugs.length ?? 0),
    0,
  );
  return [
    `status=${report.final_status}`,
    `rounds=${report.rounds_played}`,
    `winners=${report.winners.join(",") || "none"}`,
    `agent_bugs=${bugCount}`,
    `anomalies=${report.anomalies.length}`,
    `model=${report.model}`,
    `seed=${report.seed}`,
    `duration_ms=${report.duration_ms}`,
  ].join(" ");
}

export type { PlaytestOptions, PlaytestReport };
