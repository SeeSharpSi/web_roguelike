#!/usr/bin/env bun
import { spawnSync } from "node:child_process";
import { join } from "node:path";
import { runPlaytest, summarizeReport } from "./harness";
import { discoverModel } from "./llm";
import type { PlaytestOptions } from "./types";

interface CliValues {
  baseUrl: string;
  seed: string;
  commit: string;
  reportDir: string;
  players: number;
  maxTurns: number;
  agentRetries: number;
  agentTimeoutMs: number;
  agentConcurrency: number;
  temperature: number;
  maxTokens: number;
  reportMaxTokens: number;
  model: string;
  reasoningEffort: string;
  llmBaseUrl: string;
  llmRetries: number;
  verbose: boolean;
  help: boolean;
}

function usage(): string {
  return `Usage: bun run tools/agent-playtest/playtest.ts --base-url URL [options]

Runs a local multi-player AI playtest against a running devserver JSON API and
writes report.md, report.json, transcript.jsonl, and observations.jsonl.

Options:
  --base-url URL             Local dev server URL (required), e.g. http://127.0.0.1:19779
  --seed VALUE               Seed recorded in the report (set on devserver by run_test.sh)
  --commit VALUE             Commit SHA recorded in the report
  --report-dir DIR           Output directory (default: playtest-reports/<UTC timestamp>)
  --players N                Number of AI players (default: 4, range 1-8)
  --max-turns N              Safety loop cap (default: 120)
  --agent-retries N          Retries after invalid/failed model responses (default: 2)
  --agent-timeout-ms N       Per-request model timeout in ms (default: 60000)
  --agent-concurrency N      Concurrent model calls (default: 4)
  --temperature X            Sampling temperature (default: 0.6)
  --max-tokens N             Max tokens for turn responses (default: 1024)
  --report-max-tokens N      Max tokens for post-game report responses (default: 4096)
  --model NAME               Chat model (default: RUNE_AGENT_MODEL env, else discover from /models)
  --reasoning-effort LEVEL   Optional reasoning_effort request field (default: RUNE_AGENT_REASONING_EFFORT env)
  --llm-base-url URL         OpenAI-compatible base URL (default: RUNE_AGENT_BASE_URL or http://10.0.0.85:9292/v1)
  --llm-retries N            Transport/5xx retries per model call (default: 2)
  --verbose                  Print progress to stderr
  --help                     Show this help

Environment:
  RUNE_AGENT_BASE_URL        OpenAI-compatible base URL, including /v1
  RUNE_AGENT_MODEL           Chat model id
  RUNE_AGENT_REASONING_EFFORT Optional reasoning_effort value (e.g. low, medium, high)
  RUNE_AGENT_API_KEY         Optional bearer token; never logged or written to reports
  RUNE_REPORT_DIR            Default report output directory
`;
}

function parseIntValue(name: string, raw: string, minimum: number, maximum: number): number {
  if (!/^\d+$/.test(raw)) {
    throw new Error(`${name} must be an integer`);
  }
  const value = Number.parseInt(raw, 10);
  if (value < minimum || value > maximum) {
    throw new Error(`${name} must be between ${minimum} and ${maximum}`);
  }
  return value;
}

function parseFloatValue(name: string, raw: string, minimum: number, maximum: number): number {
  const value = Number(raw);
  if (!Number.isFinite(value) || value < minimum || value > maximum) {
    throw new Error(`${name} must be a number between ${minimum} and ${maximum}`);
  }
  return value;
}

function parseCli(argv: string[], env: Record<string, string | undefined>): CliValues {
  const values: CliValues = {
    baseUrl: "",
    seed: env.RUNE_SEED ?? "1",
    commit: "",
    reportDir: env.RUNE_REPORT_DIR ?? join("playtest-reports", new Date().toISOString().replace(/[:.]/g, "-")),
    players: 4,
    maxTurns: 120,
    agentRetries: 2,
    agentTimeoutMs: 60000,
    agentConcurrency: 4,
    temperature: 0.6,
    maxTokens: 1024,
    reportMaxTokens: 4096,
    model: env.RUNE_AGENT_MODEL ?? "",
    reasoningEffort: env.RUNE_AGENT_REASONING_EFFORT ?? "",
    llmBaseUrl: env.RUNE_AGENT_BASE_URL ?? "http://10.0.0.85:9292/v1",
    llmRetries: 2,
    verbose: false,
    help: false,
  };

  for (let index = 0; index < argv.length; index++) {
    const argument = argv[index];
    if (argument === "--help" || argument === "-h") {
      values.help = true;
      continue;
    }
    if (argument === "--verbose") {
      values.verbose = true;
      continue;
    }
    if (!argument.startsWith("--")) {
      throw new Error(`Unexpected argument: ${argument}`);
    }
    const equalIndex = argument.indexOf("=");
    const name = equalIndex >= 0 ? argument.slice(0, equalIndex) : argument;
    let raw = equalIndex >= 0 ? argument.slice(equalIndex + 1) : "";
    if (equalIndex < 0) {
      index++;
      if (index >= argv.length) {
        throw new Error(`Missing value for ${name}`);
      }
      raw = argv[index];
    }
    switch (name) {
      case "--base-url":
        values.baseUrl = raw;
        break;
      case "--seed":
        values.seed = raw;
        break;
      case "--commit":
        values.commit = raw;
        break;
      case "--report-dir":
        values.reportDir = raw;
        break;
      case "--players":
        values.players = parseIntValue("--players", raw, 1, 8);
        break;
      case "--max-turns":
        values.maxTurns = parseIntValue("--max-turns", raw, 1, 10000);
        break;
      case "--agent-retries":
        values.agentRetries = parseIntValue("--agent-retries", raw, 0, 10);
        break;
      case "--agent-timeout-ms":
        values.agentTimeoutMs = parseIntValue("--agent-timeout-ms", raw, 1000, 600000);
        break;
      case "--agent-concurrency":
        values.agentConcurrency = parseIntValue("--agent-concurrency", raw, 1, 32);
        break;
      case "--temperature":
        values.temperature = parseFloatValue("--temperature", raw, 0, 2);
        break;
      case "--max-tokens":
        values.maxTokens = parseIntValue("--max-tokens", raw, 32, 8192);
        break;
      case "--report-max-tokens":
        values.reportMaxTokens = parseIntValue("--report-max-tokens", raw, 64, 16384);
        break;
      case "--model":
        values.model = raw;
        break;
      case "--reasoning-effort":
        values.reasoningEffort = raw.trim();
        break;
      case "--llm-base-url":
        values.llmBaseUrl = raw;
        break;
      case "--llm-retries":
        values.llmRetries = parseIntValue("--llm-retries", raw, 0, 10);
        break;
      default:
        throw new Error(`Unknown option: ${name}`);
    }
  }
  return values;
}

function detectCommit(): string {
  try {
    const result = spawnSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" });
    if (result.status === 0) {
      const sha = (result.stdout ?? "").trim();
      if (/^[0-9a-f]{40}$/.test(sha)) return sha;
    }
  } catch {
    // Report still works outside a git checkout.
  }
  return "unknown";
}

async function main(): Promise<void> {
  let cli: CliValues;
  try {
    cli = parseCli(process.argv.slice(2), process.env);
  } catch (error) {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n\n${usage()}`);
    process.exitCode = 2;
    return;
  }
  if (cli.help) {
    process.stdout.write(usage());
    return;
  }
  if (!cli.baseUrl) {
    process.stderr.write(`Missing required --base-url\n\n${usage()}`);
    process.exitCode = 2;
    return;
  }

  const apiKey = process.env.RUNE_AGENT_API_KEY;
  let model = cli.model;
  if (!model) {
    try {
      model = await discoverModel(cli.llmBaseUrl, apiKey, Math.min(cli.agentTimeoutMs, 15000));
    } catch (error) {
      process.stderr.write(
        `${error instanceof Error ? error.message : String(error)}\nSet RUNE_AGENT_MODEL or pass --model.\n`,
      );
      process.exitCode = 1;
      return;
    }
    process.stderr.write(`[playtest] auto-selected model ${model} from ${cli.llmBaseUrl}/models\n`);
  }

  const options: PlaytestOptions = {
    baseUrl: cli.baseUrl.replace(/\/+$/, ""),
    seed: cli.seed,
    commit: cli.commit || detectCommit(),
    reportDir: cli.reportDir,
    players: cli.players,
    maxTurns: cli.maxTurns,
    agentRetries: cli.agentRetries,
    agentTimeoutMs: cli.agentTimeoutMs,
    agentConcurrency: Math.min(cli.agentConcurrency, cli.players),
    temperature: cli.temperature,
    maxTokens: cli.maxTokens,
    reportMaxTokens: cli.reportMaxTokens,
    model,
    reasoningEffort: cli.reasoningEffort || undefined,
    llmBaseUrl: cli.llmBaseUrl,
    apiKey,
    llmRetries: cli.llmRetries,
    verbose: cli.verbose,
  };

  try {
    const { report } = await runPlaytest(options);
    process.stdout.write(`${summarizeReport(report)}\n`);
    process.stdout.write(`report: ${join(options.reportDir, "report.md")}\n`);
    process.stdout.write(`json: ${join(options.reportDir, "report.json")}\n`);
  } catch (error) {
    process.stderr.write(`Playtest failed: ${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 1;
  }
}

if (import.meta.main) {
  await main();
}
