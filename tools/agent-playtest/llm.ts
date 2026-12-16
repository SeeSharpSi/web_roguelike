export interface ChatMessage {
  role: "system" | "user" | "assistant";
  content: string;
}

export interface LlmConfig {
  baseUrl: string;
  model: string;
  reasoningEffort?: string;
  apiKey?: string;
  timeoutMs: number;
  retries: number;
  temperature: number;
  maxTokens: number;
}

export class LlmError extends Error {
  readonly status: number;
  readonly retryable: boolean;

  constructor(status: number, message: string, retryable: boolean) {
    super(message);
    this.name = "LlmError";
    this.status = status;
    this.retryable = retryable;
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export function apiUrl(baseUrl: string, path: string): string {
  const trimmed = baseUrl.replace(/\/+$/, "");
  const root = trimmed.endsWith("/v1") ? trimmed : `${trimmed}/v1`;
  return `${root}/${path.replace(/^\/+/, "")}`;
}

function authHeaders(apiKey?: string): Record<string, string> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (apiKey && apiKey.trim() !== "") {
    headers.Authorization = `Bearer ${apiKey.trim()}`;
  }
  return headers;
}

function errorBodyText(text: string): string {
  const compact = text.replace(/\s+/g, " ").trim();
  return compact.length > 300 ? `${compact.slice(0, 300)}...` : compact;
}

export function isFatalLlmError(error: unknown): boolean {
  if (!(error instanceof LlmError)) {
    return false;
  }
  if (error.message.includes("usage limit reached") || error.message.includes("GoUsageLimitError")) {
    return true;
  }
  return error.status === 0 || (error.status >= 400 && error.status < 500 && error.status !== 429 && error.status !== 408);
}

export async function discoverModel(
  baseUrl: string,
  apiKey: string | undefined,
  timeoutMs: number,
): Promise<string> {
  let response: Response;
  try {
    response = await fetch(apiUrl(baseUrl, "models"), {
      method: "GET",
      headers: { ...authHeaders(apiKey), "User-Agent": "rune-agent-playtest/1.0" },
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    throw new LlmError(0, `Could not reach model server at ${apiUrl(baseUrl, "models")}: ${message}`, false);
  }
  const text = await response.text();
  if (!response.ok) {
    throw new LlmError(response.status, `Model discovery failed (${response.status}): ${errorBodyText(text)}`, false);
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    throw new LlmError(response.status, "Model discovery returned non-JSON response", false);
  }
  const data = (parsed as { data?: unknown }).data;
  if (!Array.isArray(data)) {
    throw new LlmError(response.status, "Model discovery response has no data array", false);
  }
  const entries = data
    .map((entry) => entry as { id?: unknown; architecture?: { input_modalities?: unknown } })
    .filter((entry) => typeof entry.id === "string" && entry.id.length > 0)
    .map((entry) => ({
      id: entry.id as string,
      text:
        !Array.isArray(entry.architecture?.input_modalities) ||
        entry.architecture.input_modalities.includes("text"),
    }))
    .filter((entry) => entry.text)
    .filter((entry) => !/transcribe|whisper|embed|tts|speech|audio|image/i.test(entry.id));
  if (entries.length === 0) {
    throw new LlmError(404, "No chat model found; set RUNE_AGENT_MODEL or --model", false);
  }
  return entries[0].id;
}

function contentText(content: unknown): string {
  if (typeof content === "string") {
    return content;
  }
  if (Array.isArray(content)) {
    return content
      .map((part) => {
        if (typeof part === "string") return part;
        if (part && typeof part === "object" && typeof (part as { text?: unknown }).text === "string") {
          return (part as { text: string }).text;
        }
        return "";
      })
      .join("");
  }
  return "";
}

export async function chatCompletion(
  config: LlmConfig,
  messages: ChatMessage[],
  overrides?: { temperature?: number; maxTokens?: number; sessionId?: string },
): Promise<string> {
  const url = apiUrl(config.baseUrl, "chat/completions");
  const requestBody: Record<string, unknown> = {
    model: config.model,
    messages,
    temperature: overrides?.temperature ?? config.temperature,
    max_tokens: overrides?.maxTokens ?? config.maxTokens,
    stream: false,
  };
  if (config.reasoningEffort && config.reasoningEffort.trim() !== "") {
    requestBody.reasoning_effort = config.reasoningEffort.trim();
  }
  const body = JSON.stringify(requestBody);

  let lastError: LlmError | null = null;
  for (let attempt = 0; attempt <= config.retries; attempt++) {
    let response: Response;
    try {
      const headers: Record<string, string> = {
        ...authHeaders(config.apiKey),
        "User-Agent": "rune-agent-playtest/1.0",
      };
      if (overrides?.sessionId) {
        headers["x-opencode-session"] = overrides.sessionId;
      }
      response = await fetch(url, {
        method: "POST",
        headers,
        body,
        signal: AbortSignal.timeout(config.timeoutMs),
      });
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      lastError = new LlmError(0, `Model request failed: ${message}`, true);
      if (attempt < config.retries) {
        await sleep(400 * (attempt + 1));
        continue;
      }
      break;
    }

    const text = await response.text();
    if (!response.ok) {
      const usageLimitExceeded =
        text.includes("GoUsageLimitError") || text.toLowerCase().includes("usage limit reached");
      const retryable =
        !usageLimitExceeded && (response.status === 408 || response.status === 429 || response.status >= 500);
      lastError = new LlmError(
        response.status,
        `Model request failed (${response.status}): ${errorBodyText(text)}`,
        retryable,
      );
      if (retryable && attempt < config.retries) {
        await sleep(500 * (attempt + 1));
        continue;
      }
      throw lastError;
    }

    let parsed: unknown;
    try {
      parsed = JSON.parse(text);
    } catch {
      lastError = new LlmError(response.status, "Model response was not valid JSON", true);
      if (attempt < config.retries) {
        continue;
      }
      break;
    }
    const choices = (parsed as { choices?: unknown }).choices;
    if (!Array.isArray(choices) || choices.length === 0) {
      lastError = new LlmError(response.status, "Model response contained no choices", true);
      if (attempt < config.retries) {
        continue;
      }
      break;
    }
    const message = (choices[0] as { message?: { content?: unknown } }).message;
    const content = contentText(message?.content).trim();
    if (content === "") {
      lastError = new LlmError(response.status, "Model response contained empty content", true);
      if (attempt < config.retries) {
        continue;
      }
      break;
    }
    return content;
  }
  throw lastError ?? new LlmError(0, "Model request failed", false);
}

function tryParseObject(candidate: string): Record<string, unknown> | null {
  try {
    const parsed = JSON.parse(candidate);
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
  } catch {
    // Not the JSON object; keep scanning.
  }
  return null;
}

// extractJsonObject finds and parses the first JSON object in model output,
// tolerating code fences, prose, and braces inside quoted strings.
export function extractJsonObject(text: string): Record<string, unknown> {
  const direct = tryParseObject(text.trim());
  if (direct) return direct;

  for (let start = 0; start < text.length; start++) {
    if (text[start] !== "{") continue;
    let depth = 0;
    let inString = false;
    let escaped = false;
    for (let index = start; index < text.length; index++) {
      const char = text[index];
      if (inString) {
        if (escaped) {
          escaped = false;
        } else if (char === "\\") {
          escaped = true;
        } else if (char === "\"") {
          inString = false;
        }
        continue;
      }
      if (char === "\"") {
        inString = true;
      } else if (char === "{") {
        depth++;
      } else if (char === "}") {
        depth--;
        if (depth === 0) {
          const parsed = tryParseObject(text.slice(start, index + 1));
          if (parsed) return parsed;
          break;
        }
      }
    }
  }
  throw new Error("response did not contain a valid JSON object");
}
