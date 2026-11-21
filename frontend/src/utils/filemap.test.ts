import { describe, expect, it } from "vitest";
import { blockSizeBytes, blockStates } from "./filemap";
import { errorKeyForCode, errorMessage } from "./errors";
import { makeDownload } from "../test/fixtures";

describe("blockStates", () => {
  it("marks downloaded, writing and pending blocks", () => {
    const d = makeDownload({
      size: 1000,
      status: "downloading",
      segments: [
        { start: 0, current: 500, end: 500, state: "finished", speed: 0, retryInSeconds: 0 },
        { start: 500, current: 600, end: 1000, state: "active", speed: 10, retryInSeconds: 0 },
      ],
    });
    const states = blockStates(d, 10);
    expect(states.slice(0, 5)).toEqual(Array(5).fill("downloaded"));
    expect(states[6]).toBe("writing");
    expect(states[9]).toBe("pending");
  });

  it("handles completed, unknown and single-connection downloads", () => {
    expect(blockStates(makeDownload({ size: 1000, status: "completed", segments: [] }), 4)).toEqual(Array(4).fill("downloaded"));
    expect(blockStates(makeDownload({ size: -1, status: "downloading" }), 3)).toEqual(Array(3).fill("pending"));
    expect(blockStates(makeDownload({ size: -1, status: "completed" }), 2)).toEqual(Array(2).fill("downloaded"));
    const single = blockStates(makeDownload({ size: 100, downloaded: 50, status: "downloading", segments: [] }), 4);
    expect(single).toEqual(["downloaded", "downloaded", "writing", "pending"]);
    const paused = blockStates(makeDownload({ size: 100, downloaded: 50, status: "paused", segments: [] }), 4);
    expect(paused).toEqual(["downloaded", "downloaded", "pending", "pending"]);
    expect(blockSizeBytes(240_000)).toBe(1000);
    expect(blockSizeBytes(-1)).toBe(0);
  });
});

describe("error messages", () => {
  it("maps codes to keys with fallbacks", () => {
    expect(errorKeyForCode("")).toBe("");
    expect(errorKeyForCode("disk_full")).toBe("errors.disk_full");
    expect(errorKeyForCode("errors.network")).toBe("errors.network");
    expect(errorKeyForCode("http_404")).toBe("errors.http_404");
    expect(errorKeyForCode("http_502")).toBe("errors.http_other");
    expect(errorKeyForCode("strange")).toBe("errors.unknown");
  });

  it("fills parameters", () => {
    expect(errorMessage("disk_full", { folder: "D:\\x", needed: "5 GB" })).toContain("D:\\x");
    expect(errorMessage("http_502")).toContain("502");
    expect(errorMessage("")).toBe("");
  });
});
