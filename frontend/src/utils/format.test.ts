import { describe, expect, it } from "vitest";
import { formatBytes, formatBytesParts, formatDateTime, formatEta, formatInteger, formatPercent, formatSpeed, formatSpeedParts, progressRatio, splitBytes, unknownValue } from "./format";

describe("formatBytes", () => {
  it("uses decimal units", () => {
    expect(formatBytes(0, "en-US")).toBe("0 B");
    expect(formatBytes(999, "en-US")).toBe("999 B");
    expect(formatBytes(1000, "en-US")).toBe("1.00 kB");
    expect(formatBytes(6_100_000_000, "en-US")).toBe("6.10 GB");
    expect(formatBytes(1e12, "en-US")).toBe("1.00 TB");
    expect(formatBytes(123_456_789, "en-US")).toBe("123 MB");
    expect(formatBytes(12_345_678, "en-US")).toBe("12.3 MB");
  });

  it("localizes the decimal separator", () => {
    expect(formatBytes(3_780_000_000, "id-ID")).toBe("3,78 GB");
  });

  it("handles unknown sizes", () => {
    expect(formatBytes(-1, "en-US")).toBe(unknownValue);
    expect(formatBytes(Number.NaN, "en-US")).toBe(unknownValue);
    expect(formatBytesParts(-1, "en-US")).toEqual({ value: unknownValue, unit: "" });
    expect(splitBytes(1e18).unit).toBe("PB");
  });
});

describe("formatSpeed", () => {
  it("formats per second with one decimal", () => {
    expect(formatSpeed(11_800_000, "en-US")).toBe("11.8 MB/s");
    expect(formatSpeed(11_800_000, "id-ID")).toBe("11,8 MB/s");
    expect(formatSpeed(0, "en-US")).toBe("0 B/s");
    expect(formatSpeed(999, "en-US")).toBe("999 B/s");
    expect(formatSpeed(1000, "en-US")).toBe("1.0 kB/s");
    expect(formatSpeedParts(2_500_000, "en-US")).toEqual({ value: "2.5", unit: "MB/s" });
  });

  it("handles invalid values", () => {
    expect(formatSpeed(-5, "en-US")).toBe(unknownValue);
    expect(formatSpeed(Number.POSITIVE_INFINITY, "en-US")).toBe(unknownValue);
  });
});

describe("formatEta", () => {
  it("formats seconds, minutes and hours", () => {
    expect(formatEta(0, "en")).toBe("0 s");
    expect(formatEta(59.4, "en")).toBe("59 s");
    expect(formatEta(192, "en")).toBe("3 min 12 s");
    expect(formatEta(3725, "en")).toBe("1 h 2 min");
    expect(formatEta(192, "id")).toBe("3 mnt 12 dtk");
    expect(formatEta(192, "fr")).toBe("3 min 12 s");
  });

  it("returns a dash when unknown", () => {
    expect(formatEta(-1, "en")).toBe(unknownValue);
    expect(formatEta(Number.NaN, "en")).toBe(unknownValue);
  });
});

describe("formatPercent", () => {
  it("floors and clamps", () => {
    expect(formatPercent(0, 1000, "en-US")).toBe("0%");
    expect(formatPercent(999, 1000, "en-US")).toBe("99%");
    expect(formatPercent(1000, 1000, "en-US")).toBe("100%");
    expect(formatPercent(2000, 1000, "en-US")).toBe("100%");
    expect(formatPercent(5, -1, "en-US")).toBe(unknownValue);
    expect(formatPercent(0, 0, "en-US")).toBe("100%");
  });

  it("computes progress ratios", () => {
    expect(progressRatio(5, 10)).toBe(0.5);
    expect(progressRatio(5, 0)).toBe(0);
    expect(progressRatio(-5, 10)).toBe(0);
  });
});

describe("other formatters", () => {
  it("formats dates and integers", () => {
    expect(formatDateTime("", "en-US")).toBe(unknownValue);
    expect(formatDateTime("garbage", "en-US")).toBe(unknownValue);
    expect(formatDateTime("2026-11-14T07:31:00Z", "en-US")).toMatch(/2026/);
    expect(formatInteger(12345, "en-US")).toBe("12,345");
    expect(formatInteger(12345, "id-ID")).toBe("12.345");
  });
});
