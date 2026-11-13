import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { makeSettings } from "../test/fixtures";
import { useSettings } from "../stores/settings";
import { useToasts } from "../stores/toasts";

const api = vi.hoisted(() => ({
  probe: vi.fn(),
  add: vi.fn(),
  clipboardText: vi.fn(),
  chooseFolder: vi.fn(),
}));

vi.mock("../services/api", () => ({
  downloadsApi: { probe: api.probe, add: api.add },
  settingsApi: { chooseFolder: api.chooseFolder },
  systemApi: { clipboardText: api.clipboardText },
  errorKeyOf: (e: unknown) => (e instanceof Error ? e.message : "errors.unknown"),
}));

const addMany = vi.hoisted(() => vi.fn());
vi.mock("../backend", () => ({
  backend: { addMany, cancel: vi.fn(), listDownloads: vi.fn(), loadSettings: vi.fn(), saveSettings: vi.fn(), pendingPrompt: vi.fn(), takeOpenAddUrl: vi.fn() },
}));

import AddUrlDialog from "./AddUrlDialog.vue";

const probeResult = {
  url: "https://x.test/movie.mkv", finalUrl: "https://x.test/movie.mkv", fileName: "movie.mkv", contentType: "video/x-matroska",
  category: "Video", size: 6_100_000_000, resumable: true, directory: "/dl/Video", errorCode: "",
};

async function mountDialog(initialText = "") {
  const wrapper = mount(AddUrlDialog, { props: { initialText }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

describe("AddUrlDialog", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    useSettings().apply(makeSettings({ downloadRoot: "/dl" }));
    api.clipboardText.mockResolvedValue("");
    api.probe.mockResolvedValue(probeResult);
    api.add.mockResolvedValue("new-id");
    addMany.mockResolvedValue([]);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.clearAllMocks();
    useToasts().clear();
    document.body.innerHTML = "";
  });

  it("keeps Download now disabled until the URL is valid", async () => {
    const wrapper = await mountDialog();
    const button = wrapper.get("[data-testid=download-now]");
    expect(button.attributes("disabled")).toBeDefined();
    await wrapper.get("[data-testid=url-input]").setValue("not a link");
    expect(wrapper.find("[data-testid=invalid-url]").exists()).toBe(true);
    expect(button.attributes("disabled")).toBeDefined();
    await wrapper.get("[data-testid=url-input]").setValue("https://x.test/movie.mkv");
    expect(button.attributes("disabled")).toBeUndefined();
    wrapper.unmount();
  });

  it("probes after a 400 ms pause and shows the result", async () => {
    const wrapper = await mountDialog("https://x.test/movie.mkv");
    expect(wrapper.find("[data-testid=checking]").exists()).toBe(true);
    expect(api.probe).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(api.probe).toHaveBeenCalledWith("https://x.test/movie.mkv");
    const info = wrapper.get("[data-testid=probe-info]").text();
    expect(info).toContain("6.10 GB");
    expect(info).toContain("Yes");
    expect((wrapper.find("input:not([readonly])").element as HTMLInputElement).value).toBe("movie.mkv");
    expect((wrapper.find("input[readonly]").element as HTMLInputElement).value).toBe("/dl/Video");
    wrapper.unmount();
  });

  it("shows probe errors inline but still allows starting", async () => {
    api.probe.mockResolvedValue({ ...probeResult, errorCode: "http_403" });
    const wrapper = await mountDialog("https://x.test/secret.zip");
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(wrapper.get("[data-testid=probe-error]").text()).toContain("refused access");
    expect(wrapper.get("[data-testid=download-now]").attributes("disabled")).toBeUndefined();
    await wrapper.get("[data-testid=download-now]").trigger("click");
    await flushPromises();
    expect(api.add).toHaveBeenCalledWith(expect.objectContaining({ url: "https://x.test/secret.zip", startNow: true, connections: 8 }));
    expect(wrapper.emitted("close")).toBeTruthy();
    wrapper.unmount();
  });

  it("adds to the queue with user edits", async () => {
    const wrapper = await mountDialog("https://x.test/movie.mkv");
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    const nameInput = wrapper.find("input:not([readonly])");
    await nameInput.setValue("renamed.mkv");
    await wrapper.get("select").setValue("Documents");
    await wrapper.get("input[type=range]").setValue("20");
    expect(wrapper.text()).toContain("More than 16");
    await wrapper.get("[data-testid=add-queue]").trigger("click");
    await flushPromises();
    expect(api.add).toHaveBeenCalledWith(expect.objectContaining({ fileName: "renamed.mkv", category: "Documents", directory: "/dl/Documents", startNow: false, connections: 20 }));
    wrapper.unmount();
  });

  it("uses batch mode for several links and prefills from the clipboard", async () => {
    api.clipboardText.mockResolvedValue("https://x.test/a.zip\nhttps://x.test/b.zip");
    const wrapper = await mountDialog();
    expect(wrapper.text()).toContain("2 links");
    await wrapper.get("[data-testid=download-now]").trigger("click");
    await flushPromises();
    expect(addMany).toHaveBeenCalledWith(["https://x.test/a.zip", "https://x.test/b.zip"]);
    wrapper.unmount();
  });

  it("reports add failures and probe exceptions", async () => {
    api.probe.mockRejectedValue(new Error("errors.network"));
    api.add.mockRejectedValue(new Error("errors.invalid_url"));
    const wrapper = await mountDialog("https://x.test/x.zip");
    await vi.advanceTimersByTimeAsync(400);
    await flushPromises();
    expect(wrapper.get("[data-testid=probe-error]").text()).toContain("connection failed");
    await wrapper.get("[data-testid=download-now]").trigger("click");
    await flushPromises();
    expect(useToasts().toasts.at(-1)?.tone).toBe("error");
    expect(wrapper.emitted("close")).toBeFalsy();
    wrapper.unmount();
  });
});
