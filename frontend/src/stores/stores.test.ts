import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useDownloads } from "./downloads";
import { useToasts, toastDuration } from "./toasts";
import { useSettings } from "./settings";
import { usePrompts, promptDuration } from "./prompts";
import { makeDownload, makeSettings } from "../test/fixtures";
import { locale } from "../i18n/useI18n";

describe("downloads store", () => {
  const store = useDownloads();
  beforeEach(() => store.reset());

  it("applies an added → progress → completed sequence", () => {
    const d = makeDownload({ status: "queued" });
    store.upsert(d);
    expect(store.counts.value.queued).toBe(1);
    store.upsert({ ...d, status: "downloading", speed: 2000, activeConnections: 4, downloaded: 100 });
    store.applyProgress([{ ...d, status: "downloading", speed: 3000, activeConnections: 8, downloaded: 500 }]);
    expect(store.counts.value.downloading).toBe(1);
    expect(store.totalSpeed.value).toBe(3000);
    expect(store.connectionsOpen.value).toBe(8);
    expect(store.get(d.id)?.downloaded).toBe(500);
    store.upsert({ ...d, status: "completed", downloaded: 1000, completedAt: new Date().toISOString() });
    expect(store.counts.value.completed).toBe(1);
    expect(store.counts.value.downloading).toBe(0);
    expect(store.completedOn(new Date())).toEqual({ count: 1, bytes: 1000 });
    expect(store.completedOn(new Date(2000, 0, 1)).count).toBe(0);
  });

  it("ignores progress for unknown or removed downloads", () => {
    const d = makeDownload();
    store.applyProgress([d]);
    expect(store.items.size).toBe(0);
    store.upsert(d);
    store.toggleSelected(d.id);
    store.focusId.value = d.id;
    store.remove(d.id);
    store.upsert(d);
    store.setAll([d]);
    expect(store.items.size).toBe(0);
    expect(store.selected.size).toBe(0);
    expect(store.focusId.value).toBeNull();
  });

  it("filters by status, category and search", () => {
    store.setAll([
      makeDownload({ fileName: "movie.mkv", category: "Video", status: "downloading" }),
      makeDownload({ fileName: "song.mp3", category: "Music", status: "paused" }),
      makeDownload({ fileName: "setup.exe", category: "Programs", status: "failed" }),
      makeDownload({ fileName: "other.bin", category: "Other", status: "probing" }),
    ]);
    expect(store.counts.value).toMatchObject({ all: 4, downloading: 2, paused: 1, failed: 1, queued: 0 });
    expect(store.categoryCounts.value).toMatchObject({ Video: 1, Music: 1, Programs: 1, Other: 1, Archives: 0 });
    store.filter.status = "downloading";
    expect(store.visible.value.map((d) => d.fileName).sort()).toEqual(["movie.mkv", "other.bin"]);
    store.filter.status = "all";
    store.filter.category = "Music";
    expect(store.visible.value.map((d) => d.fileName)).toEqual(["song.mp3"]);
    store.filter.category = null;
    store.search.value = "SET";
    expect(store.visible.value.map((d) => d.fileName)).toEqual(["setup.exe"]);
  });

  it("sorts", () => {
    const a = makeDownload({ fileName: "b.zip", size: 10, downloaded: 9 });
    const b = makeDownload({ fileName: "a.zip", size: 30, downloaded: 3 });
    store.setAll([a, b]);
    store.sortKey.value = "newest";
    expect(store.visible.value[0].id).toBe(b.id);
    store.sortKey.value = "oldest";
    expect(store.visible.value[0].id).toBe(a.id);
    store.sortKey.value = "name";
    expect(store.visible.value[0].id).toBe(b.id);
    store.sortKey.value = "size";
    expect(store.visible.value[0].id).toBe(b.id);
    store.sortKey.value = "progress";
    expect(store.visible.value[0].id).toBe(a.id);
  });

  it("tracks selection and active duplicates", () => {
    const a = makeDownload({ url: "https://x.test/a.zip", status: "downloading" });
    const done = makeDownload({ url: "https://x.test/b.zip", status: "completed" });
    store.setAll([a, done]);
    store.toggleSelected(a.id);
    store.toggleSelected(done.id);
    store.toggleSelected(done.id);
    expect([...store.selected]).toEqual([a.id]);
    store.setSelection([done.id]);
    expect([...store.selected]).toEqual([done.id]);
    expect(store.findActiveByUrl("https://x.test/a.zip")?.id).toBe(a.id);
    expect(store.findActiveByUrl("https://x.test/b.zip")).toBeUndefined();
    store.setAll([a]);
    expect(store.selected.size).toBe(0);
  });
});

describe("toasts store", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    useToasts().clear();
    vi.useRealTimers();
  });

  it("auto-dismisses after five seconds", () => {
    const toasts = useToasts();
    toasts.push("hello");
    expect(toasts.toasts.length).toBe(1);
    vi.advanceTimersByTime(toastDuration);
    expect(toasts.toasts.length).toBe(0);
  });

  it("runs actions and caps the stack", () => {
    const toasts = useToasts();
    const action = vi.fn();
    const id = toasts.push("undo me", { actionLabel: "Undo", action, tone: "error" });
    expect(toasts.toasts[0].tone).toBe("error");
    toasts.runAction(id);
    expect(action).toHaveBeenCalledOnce();
    expect(toasts.toasts.length).toBe(0);
    for (let i = 0; i < 6; i++) {
      toasts.push(`t${i}`);
    }
    expect(toasts.toasts.length).toBe(4);
    expect(toasts.toasts[0].message).toBe("t2");
    toasts.dismiss(9999);
    toasts.runAction(9999);
  });
});

describe("settings store", () => {
  it("loads, updates optimistically and rolls back on failure", async () => {
    const settings = useSettings();
    const saved = makeSettings({ language: "id" });
    const backend = { get: vi.fn().mockResolvedValue(makeSettings()), save: vi.fn().mockResolvedValue(saved) };
    await settings.load(backend);
    expect(settings.current.value?.language).toBe("en");
    await settings.update(backend, { language: "id" });
    expect(locale.value).toBe("id");
    expect(document.documentElement.lang).toBe("id");
    backend.save.mockRejectedValueOnce(new Error("errors.settings_not_saved"));
    await expect(settings.update(backend, { rowDensity: "compact" })).rejects.toThrow();
    expect(settings.current.value?.rowDensity).toBe("comfortable");
    settings.current.value = null;
    await expect(settings.update(backend, {})).rejects.toThrow();
    settings.apply(makeSettings());
  });
});

describe("prompts store", () => {
  it("shows and hides the clipboard prompt", () => {
    vi.useFakeTimers();
    const prompts = usePrompts();
    prompts.show({ url: "https://x.test/a.zip", fileName: "a.zip", host: "x.test" });
    prompts.show({ url: "https://x.test/b.zip", fileName: "b.zip", host: "x.test" });
    expect(prompts.prompt.value?.fileName).toBe("b.zip");
    vi.advanceTimersByTime(promptDuration);
    expect(prompts.prompt.value).toBeNull();
    prompts.hide();
    vi.useRealTimers();
  });
});
