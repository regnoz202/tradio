import { describe, expect, it, vi } from "vitest";
import type { BrowserApi } from "../src/browserApi";
import { Handoff, settingsKey } from "../src/handoff";
import type { PingResult, TradioClient } from "../src/client";

function fakeApi(stored: Record<string, unknown> = {}) {
  const storage: Record<string, unknown> = { ...stored };
  const api = {
    downloads: {
      onCreated: { addListener: vi.fn() },
      cancel: vi.fn().mockResolvedValue(undefined),
      erase: vi.fn().mockResolvedValue([]),
      download: vi.fn().mockResolvedValue(7),
    },
    cookies: { getAll: vi.fn().mockResolvedValue([{ name: "sid", value: "42" }]) },
    contextMenus: { create: vi.fn(), removeAll: vi.fn(), onClicked: { addListener: vi.fn() } },
    storage: {
      local: {
        get: vi.fn(async (key: string) => ({ [key]: storage[key] })),
        set: vi.fn(async (items: Record<string, unknown>) => Object.assign(storage, items)),
      },
    },
    action: { setBadgeText: vi.fn().mockResolvedValue(undefined), setBadgeBackgroundColor: vi.fn().mockResolvedValue(undefined) },
    runtime: { onInstalled: { addListener: vi.fn() }, onStartup: { addListener: vi.fn() }, onMessage: { addListener: vi.fn() }, sendMessage: vi.fn() },
    i18n: { getMessage: vi.fn((name: string) => name), getUILanguage: () => "en" },
  };
  return { api, storage, typed: api as unknown as BrowserApi };
}

function fakeClient(state: PingResult["state"], send: () => Promise<string> = async () => "id") {
  return {
    ping: vi.fn(async (): Promise<PingResult> => ({ state, port: state === "not-running" ? null : 41733, version: "1.0.0" })),
    send: vi.fn(send),
    forget: vi.fn(),
  } as unknown as TradioClient & { ping: ReturnType<typeof vi.fn>; send: ReturnType<typeof vi.fn>; forget: ReturnType<typeof vi.fn> };
}

const item = { id: 3, url: "https://cdn.test/a.iso", referrer: "https://cdn.test/", filename: "/home/a/a.iso", totalBytes: 50_000_000 };

describe("Handoff", () => {
  it("cancels the browser download and sends it to Tradio", async () => {
    const { api, typed } = fakeApi({ [settingsKey]: { token: "tok" } });
    const client = fakeClient("connected");
    const handoff = new Handoff(typed, client, "UA");
    expect(await handoff.onCreated(item)).toBe("sent");
    expect(api.downloads.cancel).toHaveBeenCalledWith(3);
    expect(api.downloads.erase).toHaveBeenCalledWith({ id: 3 });
    expect(client.send).toHaveBeenCalledWith("tok", { url: item.url, referrer: item.referrer, cookies: "sid=42", userAgent: "UA", fileName: "a.iso", fileSize: 50_000_000 });
    expect(api.downloads.download).not.toHaveBeenCalled();
  });

  it("leaves the download to the browser when Tradio is not reachable or the file is small", async () => {
    const { api, typed } = fakeApi({ [settingsKey]: { token: "tok" } });
    const handoff = new Handoff(typed, fakeClient("not-running"), "UA");
    expect(await handoff.onCreated(item)).toBe("skipped");
    expect(await new Handoff(typed, fakeClient("not-paired"), "UA").onCreated(item)).toBe("skipped");
    expect(await new Handoff(typed, fakeClient("connected"), "UA").onCreated({ ...item, totalBytes: 10 })).toBe("skipped");
    expect(api.downloads.cancel).not.toHaveBeenCalled();
  });

  it("restarts the download in the browser when the POST fails", async () => {
    const { api, typed } = fakeApi({ [settingsKey]: { token: "tok" } });
    let now = 1000;
    const client = fakeClient("connected", async () => { throw new Error("status 500"); });
    const handoff = new Handoff(typed, client, "UA", () => now);
    expect(await handoff.onCreated(item)).toBe("fallback");
    expect(api.downloads.download).toHaveBeenCalledWith({ url: item.url });
    expect(api.action.setBadgeText).toHaveBeenLastCalledWith({ text: "!" });
    expect(await handoff.onCreated({ ...item, id: 4 })).toBe("skipped");
    expect((await handoff.status()).lastError).toBe("status 500");
    now += 61_000;
    client.send.mockResolvedValue("ok");
    expect(await handoff.onCreated({ ...item, id: 5 })).toBe("sent");
    expect(api.action.setBadgeText).toHaveBeenLastCalledWith({ text: "" });
  });

  it("sends context menu links without a size threshold", async () => {
    const { typed } = fakeApi({ [settingsKey]: { token: "tok", thresholdMB: 100 } });
    const client = fakeClient("connected");
    const handoff = new Handoff(typed, client, "UA");
    expect(await handoff.sendLink("https://cdn.test/tiny.txt", "https://cdn.test/page")).toBe("sent");
    expect(client.send.mock.calls[0][1]).toMatchObject({ url: "https://cdn.test/tiny.txt", referrer: "https://cdn.test/page" });
  });

  it("saves settings, reports status and clears errors", async () => {
    const { storage, typed } = fakeApi();
    const client = fakeClient("not-paired");
    const handoff = new Handoff(typed, client, "UA");
    expect((await handoff.settings()).enabled).toBe(true);
    const saved = await handoff.saveSettings({ token: " new ", thresholdMB: 5 });
    expect(saved).toMatchObject({ token: "new", thresholdMB: 5 });
    expect(storage[settingsKey]).toMatchObject({ token: "new" });
    expect(client.forget).toHaveBeenCalled();
    expect(await handoff.status()).toEqual({ state: "not-paired", version: "1.0.0", lastError: "" });
    await handoff.clearError();
  });
});
