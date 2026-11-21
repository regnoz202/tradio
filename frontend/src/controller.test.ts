import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Backend } from "./controller";
import { addDialog, askConfirm, closeAddDialog, closeConfirm, confirmState, handlePaste, initialize, isEditableTarget } from "./controller";
import { useDownloads } from "./stores/downloads";
import { useSettings } from "./stores/settings";
import { useToasts } from "./stores/toasts";
import { usePrompts } from "./stores/prompts";
import { makeDownload, makeSettings } from "./test/fixtures";

function fakeBackend(overrides: Partial<Backend> = {}): Backend {
  return {
    listDownloads: vi.fn().mockResolvedValue([]),
    addMany: vi.fn().mockImplementation(async (urls: string[]) => urls.map((url, i) => ({ url, id: `new-${i}`, duplicate: false, errorCode: "" }))),
    cancel: vi.fn().mockResolvedValue(undefined),
    loadSettings: vi.fn().mockResolvedValue(makeSettings()),
    saveSettings: vi.fn().mockImplementation(async (s) => s),
    pendingPrompt: vi.fn().mockResolvedValue(null),
    takeOpenAddUrl: vi.fn().mockResolvedValue(false),
    ...overrides,
  };
}

describe("paste to download", () => {
  beforeEach(() => {
    useDownloads().reset();
    useToasts().clear();
    closeAddDialog();
  });

  it("starts downloads immediately when the setting is on", async () => {
    const backend = fakeBackend();
    useSettings().apply(makeSettings({ pasteStartsDownload: true }));
    await handlePaste(backend, "https://x.test/a.zip");
    expect(backend.addMany).toHaveBeenCalledWith(["https://x.test/a.zip"]);
    expect(addDialog.open).toBe(false);
    const toast = useToasts().toasts[0];
    expect(toast.message).toContain("Downloading");
    toast.action?.();
    expect(backend.cancel).toHaveBeenCalledWith("new-0", true);
  });

  it("opens the dialog prefilled when the setting is off", async () => {
    const backend = fakeBackend();
    useSettings().apply(makeSettings({ pasteStartsDownload: false }));
    await handlePaste(backend, "https://x.test/a.zip\nhttps://x.test/b.zip");
    expect(backend.addMany).not.toHaveBeenCalled();
    expect(addDialog.open).toBe(true);
    expect(addDialog.text).toBe("https://x.test/a.zip\nhttps://x.test/b.zip");
  });

  it("ignores text without links and reports duplicates", async () => {
    const backend = fakeBackend();
    useSettings().apply(makeSettings());
    await handlePaste(backend, "just some words");
    expect(backend.addMany).not.toHaveBeenCalled();
    const active = makeDownload({ url: "https://x.test/a.zip", status: "downloading" });
    useDownloads().upsert(active);
    await handlePaste(backend, "https://x.test/a.zip");
    expect(backend.addMany).not.toHaveBeenCalled();
    expect(useToasts().toasts.at(-1)?.message).toBe("Already downloading");
    expect(useDownloads().focusId.value).toBe(active.id);
  });

  it("reports several additions, server duplicates and errors", async () => {
    const backend = fakeBackend({
      addMany: vi.fn().mockResolvedValue([
        { url: "https://x.test/1.zip", id: "a", duplicate: false, errorCode: "" },
        { url: "https://x.test/2.zip", id: "b", duplicate: false, errorCode: "" },
        { url: "https://x.test/3.zip", id: "c", duplicate: true, errorCode: "" },
        { url: "https://x.test/4.zip", id: "", duplicate: false, errorCode: "invalid_url" },
      ]),
    });
    useSettings().apply(makeSettings());
    await handlePaste(backend, "https://x.test/1.zip\nhttps://x.test/2.zip\nhttps://x.test/3.zip\nhttps://x.test/4.zip");
    const messages = useToasts().toasts.map((t) => t.message);
    expect(messages.some((m) => m.includes("not a valid"))).toBe(true);
    expect(messages).toContain("Already downloading");
    expect(messages).toContain("2 downloads added");
  });
});

describe("initialize", () => {
  it("loads settings, downloads, pending prompt and add-url request", async () => {
    const backend = fakeBackend({
      listDownloads: vi.fn().mockResolvedValue([makeDownload()]),
      pendingPrompt: vi.fn().mockResolvedValue({ url: "https://x.test/a.zip", fileName: "a.zip", host: "x.test" }),
      takeOpenAddUrl: vi.fn().mockResolvedValue(true),
    });
    useDownloads().reset();
    await initialize(backend);
    expect(useDownloads().items.size).toBe(1);
    expect(usePrompts().prompt.value?.fileName).toBe("a.zip");
    expect(addDialog.open).toBe(true);
    usePrompts().hide();
    closeAddDialog();
  });
});

describe("helpers", () => {
  it("detects editable targets and manages the confirm dialog", () => {
    const input = document.createElement("input");
    const div = document.createElement("div");
    expect(isEditableTarget(input)).toBe(true);
    expect(isEditableTarget(div)).toBe(false);
    expect(isEditableTarget(null)).toBe(false);
    const onConfirm = vi.fn();
    askConfirm({ title: "T", body: "B", confirmLabel: "OK", cancelLabel: "No", danger: true, onConfirm });
    expect(confirmState.open).toBe(true);
    closeConfirm();
    expect(confirmState.open).toBe(false);
    expect(confirmState.onConfirm).toBeNull();
  });
});
