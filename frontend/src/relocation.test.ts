import { beforeEach, describe, expect, it, vi } from "vitest";
import { changeDownloadRoot, downloadsUnder, moveDownloads } from "./relocation";
import { confirmState, closeConfirm } from "./controller";
import { useDownloads } from "./stores/downloads";
import { useToasts } from "./stores/toasts";
import { makeDownload } from "./test/fixtures";
import { isWithin, samePath } from "./utils/paths";

const oldRoot = String.raw`C:\Users\a\Downloads\Tradio Downloads`;
const newRoot = String.raw`D:\Media`;

function deps(result = { moved: 2, failed: 0 }) {
  return { saveRoot: vi.fn().mockResolvedValue(undefined), move: vi.fn().mockResolvedValue(result) };
}

describe("changing the download folder", () => {
  beforeEach(() => {
    useDownloads().reset();
    useToasts().clear();
    closeConfirm();
    useDownloads().setAll([
      makeDownload({ directory: String.raw`C:\Users\a\Downloads\Tradio Downloads\Video` }),
      makeDownload({ directory: "c:/users/a/downloads/tradio downloads" }),
      makeDownload({ directory: String.raw`D:\Other` }),
    ]);
  });

  it("saves the new root and asks before moving downloads", async () => {
    const d = deps();
    await changeDownloadRoot(oldRoot, newRoot, d);
    expect(d.saveRoot).toHaveBeenCalledWith(newRoot);
    expect(confirmState.open).toBe(true);
    expect(confirmState.body).toContain("2 downloads");
    expect(d.move).not.toHaveBeenCalled();
    confirmState.onConfirm?.();
    await vi.waitFor(() => expect(d.move).toHaveBeenCalledWith(oldRoot, newRoot));
    await vi.waitFor(() => expect(useToasts().toasts.at(-1)?.message).toBe("Moved 2 downloads"));
  });

  it("does nothing when the folder is unchanged and skips the prompt when nothing is inside", async () => {
    const d = deps();
    await changeDownloadRoot(newRoot, "d:/media/", d);
    await changeDownloadRoot(newRoot, "", d);
    expect(d.saveRoot).not.toHaveBeenCalled();
    await changeDownloadRoot(String.raw`E:\Empty`, String.raw`F:\New`, d);
    expect(d.saveRoot).toHaveBeenCalledOnce();
    expect(confirmState.open).toBe(false);
  });

  it("reports partial failures and errors", async () => {
    await moveDownloads("a", "b", deps({ moved: 1, failed: 1 }));
    expect(useToasts().toasts.at(-1)).toMatchObject({ tone: "error", message: "1 downloads could not be moved and stay in the old folder." });
    await moveDownloads("a", "b", { saveRoot: vi.fn(), move: vi.fn().mockRejectedValue(new Error("errors.move_in_progress")) });
    expect(useToasts().toasts.at(-1)?.message).toContain("already being moved");
  });

  it("counts downloads and compares paths", () => {
    expect(downloadsUnder(oldRoot)).toBe(2);
    expect(isWithin("/home/a/dl/Video", "/home/a/dl")).toBe(true);
    expect(isWithin("/home/a/dl2", "/home/a/dl")).toBe(false);
    expect(isWithin("/Home/a/dl", "/home/a/dl")).toBe(false);
    expect(isWithin("", "/x")).toBe(false);
    expect(samePath(String.raw`\\server\share\ `.trim(), String.raw`\\SERVER\share`)).toBe(true);
  });
});
