import type { PlaytestReport } from "./types";

function escapeCell(value: string): string {
  return value.replace(/\|/g, "\\|").replace(/\r?\n/g, " ");
}

export function renderMarkdownReport(report: PlaytestReport): string {
  const lines: string[] = [];
  lines.push("# Rune AI Playtest Report");
  lines.push("");
  lines.push(`- Generated: ${report.timestamp_utc}`);
  lines.push(`- Server seed: ${report.seed}`);
  lines.push(`- Commit: ${report.commit || "unknown"}`);
  lines.push(`- Local server: ${report.base_url}`);
  lines.push(
    `- Model: ${report.model}${report.reasoning_effort ? ` (reasoning effort: ${report.reasoning_effort})` : ""} (${report.llm_base_url})`,
  );
  lines.push(`- Players: ${report.players}`);
  lines.push(`- Duration: ${(report.duration_ms / 1000).toFixed(1)}s`);
  lines.push(`- Final status: ${report.final_status}`);
  lines.push(`- End reason: ${report.end_reason || "(none)"}`);
  lines.push(`- Rounds played: ${report.rounds_played}`);
  lines.push(`- Winners: ${report.winners.length > 0 ? report.winners.join(", ") : "none"}`);
  lines.push("");
  lines.push("## Final Results");
  lines.push("");
  if (report.results.length === 0) {
    lines.push("No revealed results.");
  } else {
    lines.push("| Seat | Username | Character | Alive | Role | Objective | Complete | Winner |");
    lines.push("|---:|---|---|---|---|---|---|---|");
    for (const result of report.results) {
      lines.push(
        `| P${result.seat} | ${escapeCell(result.username)} | ${escapeCell(result.character_name)} | ${result.alive ? "yes" : "no"} | ${escapeCell(result.role.label)} | ${escapeCell(result.role.objective)} | ${result.objective_complete ? "yes" : "no"} | ${result.winner ? "yes" : "no"} |`,
      );
    }
  }
  lines.push("");
  lines.push("## Harness Anomalies");
  lines.push("");
  if (report.anomalies.length === 0) {
    lines.push("No automatic invariant or transport anomalies detected.");
  } else {
    for (const anomaly of report.anomalies) {
      const context = [
        anomaly.round !== undefined ? `round ${anomaly.round}` : "",
        anomaly.seat !== undefined ? `P${anomaly.seat}` : "",
      ]
        .filter(Boolean)
        .join(", ");
      lines.push(
        `- **${anomaly.kind}**${context ? ` (${context})` : ""}: ${anomaly.message}${anomaly.details ? ` — ${anomaly.details}` : ""}`,
      );
    }
  }
  lines.push("");
  lines.push("## Agent Reports");
  for (const agent of report.agents) {
    lines.push("");
    lines.push(`### P${agent.seat} ${agent.username} (${agent.character_name})`);
    lines.push("");
    if (!agent.report) {
      lines.push(`Report unavailable${agent.error ? `: ${agent.error}` : "."}`);
      continue;
    }
    lines.push(`**Summary:** ${agent.report.summary || "(none)"}`);
    lines.push("");
    if (agent.report.bugs.length === 0) {
      lines.push("**Bugs reported:** none");
    } else {
      lines.push(`**Bugs reported (${agent.report.bugs.length}):**`);
      for (const bug of agent.report.bugs) {
        lines.push(
          `- [${bug.severity}/${bug.confidence}] **${bug.title}** (${bug.area}${bug.round !== null ? `, round ${bug.round}` : ""})`,
        );
        if (bug.expected) lines.push(`  - Expected: ${bug.expected}`);
        if (bug.actual) lines.push(`  - Actual: ${bug.actual}`);
        if (bug.repro) lines.push(`  - Repro/steps: ${bug.repro}`);
      }
    }
    lines.push("");
    lines.push(
      `**Confusions:** ${agent.report.confusions.length > 0 ? agent.report.confusions.join("; ") : "none"}`,
    );
    lines.push("");
    lines.push(
      `**Suggestions:** ${agent.report.suggestions.length > 0 ? agent.report.suggestions.join("; ") : "none"}`,
    );
  }
  lines.push("");
  lines.push("## Action Timeline");
  lines.push("");
  if (report.timeline.length === 0) {
    lines.push("No actions submitted.");
  } else {
    lines.push("| Step | Start round | Player | Action | Reason | Result |");
    lines.push("|---:|---:|---|---|---|---|");
    for (const entry of report.timeline) {
      const result = entry.response_error
        ? `error: ${entry.response_error}`
        : entry.response_status !== undefined
          ? `HTTP ${entry.response_status}`
          : "no response";
      lines.push(
        `| ${entry.step} | ${entry.start_round} | P${entry.seat} ${escapeCell(entry.username)} | ${escapeCell(entry.action_id)} (${escapeCell(entry.label)}) | ${escapeCell(entry.reason)} | ${escapeCell(result)} |`,
      );
    }
  }
  lines.push("");
  return lines.join("\n");
}
