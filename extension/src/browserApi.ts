export interface DownloadItemLike {
  id: number;
  url: string;
  finalUrl?: string;
  referrer?: string;
  filename?: string;
  totalBytes?: number;
  fileSize?: number;
}

export interface BrowserApi {
  downloads: {
    onCreated: { addListener(listener: (item: DownloadItemLike) => void): void };
    cancel(id: number): Promise<void>;
    erase(query: { id: number }): Promise<unknown>;
    download(options: { url: string }): Promise<number>;
  };
  cookies: { getAll(details: { url: string }): Promise<{ name: string; value: string }[]> };
  contextMenus: {
    create(properties: { id: string; title: string; contexts: string[] }): void;
    removeAll(): Promise<void>;
    onClicked: { addListener(listener: (info: { menuItemId: string | number; linkUrl?: string; pageUrl?: string }) => void): void };
  };
  storage: {
    local: { get(keys: string | string[] | null): Promise<Record<string, unknown>>; set(items: Record<string, unknown>): Promise<void> };
  };
  action: { setBadgeText(details: { text: string }): Promise<void>; setBadgeBackgroundColor(details: { color: string }): Promise<void> };
  runtime: {
    onInstalled: { addListener(listener: () => void): void };
    onStartup: { addListener(listener: () => void): void };
    onMessage: { addListener(listener: (message: unknown, sender: unknown, respond: (response: unknown) => void) => boolean | void): void };
    sendMessage(message: unknown): Promise<unknown>;
  };
  i18n: { getMessage(name: string, substitutions?: string | string[]): string; getUILanguage(): string };
}

export function browserApi(): BrowserApi {
  const scope = globalThis as unknown as { browser?: BrowserApi; chrome?: BrowserApi };
  const api = scope.browser ?? scope.chrome;
  if (!api) {
    throw new Error("extension APIs are not available");
  }
  return api;
}
