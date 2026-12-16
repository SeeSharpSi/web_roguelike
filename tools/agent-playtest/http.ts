import type { Observation } from "./types";

export class HttpError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "HttpError";
    this.status = status;
    this.code = code;
  }
}

export function parseSetCookieHeader(header: string): { name: string; value: string } | null {
  const pair = header.split(";", 1)[0] ?? "";
  const index = pair.indexOf("=");
  if (index <= 0) {
    return null;
  }
  const name = pair.slice(0, index).trim();
  const value = pair.slice(index + 1).trim();
  if (!name) {
    return null;
  }
  return { name, value };
}

export class GameClient {
  private readonly cookies = new Map<string, string>();
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl.replace(/\/+$/, "");
  }

  cookieHeader(): string {
    return Array.from(this.cookies.entries())
      .map(([name, value]) => `${name}=${value}`)
      .join("; ");
  }

  private captureCookies(headers: Headers): void {
    const anyHeaders = headers as Headers & { getSetCookie?: () => string[] };
    let values: string[] = [];
    if (typeof anyHeaders.getSetCookie === "function") {
      values = anyHeaders.getSetCookie();
    } else {
      const single = headers.get("set-cookie");
      if (single) {
        values = [single];
      }
    }
    for (const value of values) {
      const parsed = parseSetCookieHeader(value);
      if (!parsed) continue;
      if (parsed.value === "") {
        this.cookies.delete(parsed.name);
      } else {
        this.cookies.set(parsed.name, parsed.value);
      }
    }
  }

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    const cookie = this.cookieHeader();
    if (cookie) {
      headers.Cookie = cookie;
    }
    const init: RequestInit = {
      method,
      headers,
      redirect: "manual",
    };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }

    let response: Response;
    try {
      response = await fetch(`${this.baseUrl}${path}`, init);
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      throw new HttpError(0, "network_error", `Request to ${path} failed: ${message}`);
    }
    this.captureCookies(response.headers);

    const text = await response.text();
    let data: unknown = null;
    if (text.length > 0) {
      try {
        data = JSON.parse(text);
      } catch {
        data = null;
      }
    }
    if (response.status < 200 || response.status >= 300) {
      const errorBody = (data as { error?: { code?: string; message?: string } } | null)?.error;
      const code = typeof errorBody?.code === "string" ? errorBody.code : "http_error";
      const message =
        typeof errorBody?.message === "string"
          ? errorBody.message
          : `HTTP ${response.status} from ${method} ${path}`;
      throw new HttpError(response.status, code, message);
    }
    if (response.status === 204 || text.length === 0) {
      return undefined as T;
    }
    if (data === null) {
      throw new HttpError(response.status, "invalid_response", `Response from ${path} was not JSON`);
    }
    return data as T;
  }

  async createRoom(username: string): Promise<Observation> {
    return this.request<Observation>("POST", "/api/rooms", { username });
  }

  async joinRoom(code: string, username: string): Promise<Observation> {
    return this.request<Observation>("POST", "/api/rooms/join", { code, username });
  }

  async observation(code: string): Promise<Observation> {
    return this.request<Observation>("GET", `/api/rooms/${encodeURIComponent(code)}/observation`);
  }

  async start(code: string): Promise<Observation> {
    return this.request<Observation>("POST", `/api/rooms/${encodeURIComponent(code)}/start`, {});
  }

  async action(
    code: string,
    body: {
      action_id?: string;
      action?: string;
      direction?: string;
      item?: string;
      weapon?: string;
      distance?: number;
      count?: number;
      target_kind?: string;
      target_id?: string;
    },
  ): Promise<Observation> {
    return this.request<Observation>("POST", `/api/rooms/${encodeURIComponent(code)}/actions`, body);
  }

  async resolve(code: string): Promise<Observation> {
    return this.request<Observation>("POST", `/api/rooms/${encodeURIComponent(code)}/resolve`, {});
  }

  async finish(code: string): Promise<Observation> {
    return this.request<Observation>("POST", `/api/rooms/${encodeURIComponent(code)}/finish`, {});
  }

  async leave(code: string): Promise<{ left: boolean }> {
    return this.request<{ left: boolean }>("POST", `/api/rooms/${encodeURIComponent(code)}/leave`, {});
  }
}
