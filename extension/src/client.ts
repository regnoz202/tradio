import { pingCacheMs, portCandidates } from "./logic";
import type { DownloadRequestBody } from "./logic";

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export type ConnectionState = "connected" | "not-running" | "not-paired";

export interface PingResult {
  state: ConnectionState;
  port: number | null;
  version: string;
}

interface CachedPing {
  token: string;
  result: PingResult;
  at: number;
}

export class TradioClient {
  private port: number | null = null;
  private cached: CachedPing | null = null;

  constructor(
    private readonly fetchImpl: FetchLike,
    private readonly now: () => number = Date.now,
    private readonly timeoutMs = 1500,
  ) {}

  rememberPort(port: number | null): void {
    this.port = port;
  }

  forget(): void {
    this.cached = null;
  }

  async ping(token: string, useCache = true): Promise<PingResult> {
    if (useCache && this.cached && this.cached.token === token && this.now() - this.cached.at < pingCacheMs) {
      return this.cached.result;
    }
    const result = await this.discover(token);
    this.cached = { token, result, at: this.now() };
    return result;
  }

  private async discover(token: string): Promise<PingResult> {
    for (const port of portCandidates(this.port)) {
      const body = await this.tryPing(port, token);
      if (body) {
        this.port = port;
        return { state: body.paired ? "connected" : "not-paired", port, version: body.version };
      }
    }
    this.port = null;
    return { state: "not-running", port: null, version: "" };
  }

  private async tryPing(port: number, token: string): Promise<{ paired: boolean; version: string } | null> {
    try {
      const response = await this.request(`http://127.0.0.1:${port}/v1/ping`, { method: "GET", headers: authHeaders(token) });
      if (!response.ok) {
        return null;
      }
      const body = (await response.json()) as { app?: string; paired?: boolean; version?: string };
      return body.app === "tradio" ? { paired: body.paired === true, version: body.version ?? "" } : null;
    } catch {
      return null;
    }
  }

  async send(token: string, body: DownloadRequestBody): Promise<string> {
    const ping = await this.ping(token);
    if (ping.state !== "connected" || ping.port === null) {
      throw new Error(ping.state);
    }
    const response = await this.request(`http://127.0.0.1:${ping.port}/v1/downloads`, {
      method: "POST",
      headers: { ...authHeaders(token), "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    if (response.status !== 201) {
      this.forget();
      throw new Error(`status ${response.status}`);
    }
    const created = (await response.json()) as { id?: string };
    return created.id ?? "";
  }

  private async request(url: string, init: RequestInit): Promise<Response> {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), this.timeoutMs);
    try {
      return await this.fetchImpl(url, { ...init, signal: controller.signal });
    } finally {
      clearTimeout(timer);
    }
  }
}

function authHeaders(token: string): Record<string, string> {
  return token ? { Authorization: `Bearer ${token}` } : {};
}
