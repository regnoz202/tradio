import type { BrowserApi, DownloadItemLike } from "./browserApi";
import type { TradioClient, ConnectionState } from "./client";
import { buildRequestBody, normalizeSettings, shouldIntercept } from "./logic";
import type { ExtensionSettings } from "./logic";

export const settingsKey = "settings";
const bypassMs = 60_000;

export type HandoffResult = "sent" | "skipped" | "fallback";

export interface StatusReport {
  state: ConnectionState;
  version: string;
  lastError: string;
}

export class Handoff {
  private readonly bypass = new Map<string, number>();
  private lastError = "";

  constructor(
    private readonly api: BrowserApi,
    private readonly client: TradioClient,
    private readonly userAgent: string,
    private readonly now: () => number = Date.now,
  ) {}

  async settings(): Promise<ExtensionSettings> {
    const stored = await this.api.storage.local.get(settingsKey);
    return normalizeSettings(stored[settingsKey] as Partial<ExtensionSettings> | undefined);
  }

  async saveSettings(next: Partial<ExtensionSettings>): Promise<ExtensionSettings> {
    const merged = normalizeSettings({ ...(await this.settings()), ...next });
    await this.api.storage.local.set({ [settingsKey]: merged });
    this.client.forget();
    return merged;
  }

  private bypassed(): Set<string> {
    const now = this.now();
    for (const [url, until] of this.bypass) {
      if (until <= now) {
        this.bypass.delete(url);
      }
    }
    return new Set(this.bypass.keys());
  }

  async onCreated(item: DownloadItemLike): Promise<HandoffResult> {
    const url = item.finalUrl || item.url;
    const settings = await this.settings();
    const size = item.totalBytes ?? item.fileSize ?? 0;
    if (!shouldIntercept(settings, { url, totalBytes: size }, this.bypassed())) {
      return "skipped";
    }
    const ping = await this.client.ping(settings.token);
    if (ping.state !== "connected") {
      return "skipped";
    }
    await this.api.downloads.cancel(item.id).catch(() => undefined);
    await this.api.downloads.erase({ id: item.id }).catch(() => undefined);
    return this.hand(settings, { url, referrer: item.referrer, fileName: item.filename, fileSize: size });
  }

  async sendLink(url: string, pageUrl?: string): Promise<HandoffResult> {
    const settings = await this.settings();
    return this.hand(settings, { url, referrer: pageUrl });
  }

  private async hand(settings: ExtensionSettings, target: { url: string; referrer?: string; fileName?: string; fileSize?: number }): Promise<HandoffResult> {
    try {
      const cookies = await this.api.cookies.getAll({ url: target.url }).catch(() => []);
      await this.client.send(settings.token, buildRequestBody({ ...target, cookies, userAgent: this.userAgent }));
      await this.setError("");
      return "sent";
    } catch (error) {
      await this.fallback(target.url, error);
      return "fallback";
    }
  }

  private async fallback(url: string, error: unknown): Promise<void> {
    this.bypass.set(url, this.now() + bypassMs);
    await this.setError(error instanceof Error ? error.message : String(error));
    await this.api.downloads.download({ url }).catch(() => undefined);
  }

  private async setError(message: string): Promise<void> {
    this.lastError = message;
    await this.api.action.setBadgeText({ text: message ? "!" : "" }).catch(() => undefined);
    if (message) {
      await this.api.action.setBadgeBackgroundColor({ color: "#E0565F" }).catch(() => undefined);
    }
  }

  async status(): Promise<StatusReport> {
    const settings = await this.settings();
    const ping = await this.client.ping(settings.token, false);
    return { state: ping.state, version: ping.version, lastError: this.lastError };
  }

  async clearError(): Promise<void> {
    await this.setError("");
  }
}
