import { describe, expect, it } from "vitest";
import { baseName, buildRequestBody, defaultSettings, formatCookieHeader, hostMatches, isHttpUrl, normalizeSettings, parseExcludeList, portCandidates, shouldIntercept, skipReason } from "../src/logic";
import type { ExtensionSettings } from "../src/logic";

const settings = (overrides: Partial<ExtensionSettings> = {}): ExtensionSettings => ({ ...defaultSettings, token: "t", ...overrides });

describe("shouldIntercept", () => {
  const cases: [string, Partial<ExtensionSettings>, string, number, string | null][] = [
    ["large https file", {}, "https://cdn.test/a.iso", 5_000_000, null],
    ["unknown size is intercepted", {}, "https://cdn.test/a.iso", -1, null],
    ["zero size is unknown", {}, "https://cdn.test/a.iso", 0, null],
    ["below threshold", {}, "https://cdn.test/small.txt", 999_999, "too-small"],
    ["exactly threshold", {}, "https://cdn.test/a.bin", 1_000_000, null],
    ["custom threshold", { thresholdMB: 10 }, "https://cdn.test/a.bin", 5_000_000, "too-small"],
    ["zero threshold", { thresholdMB: 0 }, "https://cdn.test/a.bin", 1, null],
    ["disabled", { enabled: false }, "https://cdn.test/a.iso", 5_000_000, "disabled"],
    ["blob url", {}, "blob:https://x.test/uuid", 5_000_000, "unsupported-url"],
    ["data url", {}, "data:text/plain,hi", 5_000_000, "unsupported-url"],
    ["file url", {}, "file:///tmp/a", 5_000_000, "unsupported-url"],
    ["excluded domain", { exclude: ["cdn.test"] }, "https://cdn.test/a.iso", 5_000_000, "excluded"],
    ["excluded subdomain", { exclude: ["test"] }, "https://a.cdn.test/a.iso", 5_000_000, "excluded"],
    ["not excluded lookalike", { exclude: ["dn.test"] }, "https://cdn.test/a.iso", 5_000_000, null],
  ];
  it.each(cases)("%s", (_name, overrides, url, totalBytes, expected) => {
    expect(skipReason(settings(overrides), { url, totalBytes }, new Set())).toBe(expected);
    expect(shouldIntercept(settings(overrides), { url, totalBytes })).toBe(expected === null);
  });

  it("skips URLs the extension handed back to the browser", () => {
    expect(skipReason(settings(), { url: "https://cdn.test/a.iso", totalBytes: -1 }, new Set(["https://cdn.test/a.iso"]))).toBe("bypassed");
  });
});

describe("request body", () => {
  it("formats cookies as a header", () => {
    expect(formatCookieHeader([{ name: "a", value: "b" }, { name: "c", value: "d=e" }, { name: "", value: "x" }])).toBe("a=b; c=d=e");
    expect(formatCookieHeader([])).toBe("");
  });

  it("builds the POST body", () => {
    const body = buildRequestBody({
      url: "https://cdn.test/a.zip",
      referrer: "https://cdn.test/page",
      cookies: [{ name: "session", value: "1" }],
      userAgent: "UA",
      fileName: "C:\\Users\\a\\Downloads\\a.zip",
      fileSize: 1234,
    });
    expect(body).toEqual({ url: "https://cdn.test/a.zip", referrer: "https://cdn.test/page", cookies: "session=1", userAgent: "UA", fileName: "a.zip", fileSize: 1234 });
    expect(buildRequestBody({ url: "https://x.test/", cookies: [], userAgent: "UA", fileSize: -1 })).toEqual({ url: "https://x.test/", referrer: "", cookies: "", userAgent: "UA", fileName: "", fileSize: 0 });
  });

  it("handles helpers", () => {
    expect(baseName("/home/a/b.iso")).toBe("b.iso");
    expect(baseName("")).toBe("");
    expect(isHttpUrl("HTTPS://x.test")).toBe(true);
    expect(isHttpUrl("nope")).toBe(false);
    expect(hostMatches("x.test", "*.x.test")).toBe(true);
    expect(hostMatches("x.test", " ")).toBe(false);
  });
});

describe("settings", () => {
  it("parses the exclude list", () => {
    expect(parseExcludeList("Example.com\nhttps://cdn.test/path\n\n example.com ,other.test")).toEqual(["example.com", "cdn.test", "other.test"]);
  });

  it("normalizes stored settings", () => {
    expect(normalizeSettings(undefined)).toEqual(defaultSettings);
    expect(normalizeSettings({ token: " abc ", enabled: false, thresholdMB: -3, exclude: ["a", 4 as unknown as string] })).toEqual({ token: "abc", enabled: false, thresholdMB: 1, exclude: ["a"] });
    expect(normalizeSettings({ thresholdMB: 0 }).thresholdMB).toBe(0);
  });
});

describe("portCandidates", () => {
  it("tries 41733..41742 in order, remembered port first", () => {
    expect(portCandidates(null)).toEqual([41733, 41734, 41735, 41736, 41737, 41738, 41739, 41740, 41741, 41742]);
    expect(portCandidates(41740)[0]).toBe(41740);
    expect(portCandidates(41740)).toHaveLength(10);
    expect(portCandidates(8080)[0]).toBe(41733);
  });
});
