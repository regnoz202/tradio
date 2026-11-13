/// <reference types="node" />
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { catalogs, flattenKeys, hasKey, locale, setLocale, translate, useI18n } from "./useI18n";

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) {
      return sourceFiles(path);
    }
    return /\.(ts|vue)$/.test(name) && !name.endsWith(".test.ts") ? [path] : [];
  });
}

function valueOf(messages: Record<string, unknown>, key: string): unknown {
  return key.split(".").reduce<unknown>((node, part) => (node as Record<string, unknown>)?.[part], messages);
}

describe("catalogs", () => {
  const enKeys = flattenKeys(catalogs.en).sort();
  const idKeys = flattenKeys(catalogs.id).sort();

  it("have identical key sets", () => {
    expect(idKeys).toEqual(enKeys);
  });

  it("have no empty strings", () => {
    for (const key of enKeys) {
      expect(String(valueOf(catalogs.en, key)).trim(), `en ${key}`).not.toBe("");
      expect(String(valueOf(catalogs.id, key)).trim(), `id ${key}`).not.toBe("");
    }
  });

  it("contain every key used in the source", () => {
    const srcDir = join(process.cwd(), "src");
    const pattern = /\bt\(\s*["']([a-zA-Z0-9_.]+)["']/g;
    const missing: string[] = [];
    for (const file of sourceFiles(srcDir)) {
      const text = readFileSync(file, "utf8");
      for (const match of text.matchAll(pattern)) {
        if (!hasKey(match[1])) {
          missing.push(`${file}: ${match[1]}`);
        }
      }
      for (const match of text.matchAll(/translate\(\s*["']([a-zA-Z0-9_.]+)["']/g)) {
        if (!hasKey(match[1])) {
          missing.push(`${file}: ${match[1]}`);
        }
      }
    }
    expect(missing).toEqual([]);
  });
});

describe("translate", () => {
  it("interpolates and falls back", () => {
    expect(translate("toast.downloading", { name: "a.zip" }, "en")).toBe("Downloading a.zip");
    expect(translate("toast.downloading", { name: "a.zip" }, "id")).toBe("Mengunduh a.zip");
    expect(translate("missing.key", {}, "en")).toBe("missing.key");
    expect(translate("toast.downloading", {}, "en")).toBe("Downloading {name}");
  });

  it("switches locale", () => {
    setLocale("id");
    expect(locale.value).toBe("id");
    const { t, intlLocale } = useI18n();
    expect(t("nav.all")).toBe("Semua unduhan");
    expect(intlLocale.value).toBe("id-ID");
    setLocale("xx");
    expect(locale.value).toBe("en");
    expect(t("nav.all")).toBe("All downloads");
    expect(intlLocale.value).toBe("en-US");
  });
});
