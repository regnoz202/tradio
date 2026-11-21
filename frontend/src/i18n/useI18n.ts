import { computed, ref } from "vue";
import en from "./en.json";
import id from "./id.json";
import type { Language } from "../types";

type Messages = { [key: string]: string | Messages };

const catalogs: Record<Language, Messages> = { en, id };

export const locale = ref<Language>("en");

export function setLocale(next: string): void {
  locale.value = next === "id" ? "id" : "en";
  if (typeof document !== "undefined") {
    document.documentElement.lang = locale.value;
  }
}

function lookup(messages: Messages, key: string): string | undefined {
  let node: string | Messages | undefined = messages;
  for (const part of key.split(".")) {
    if (typeof node !== "object" || node === null) {
      return undefined;
    }
    node = node[part];
  }
  return typeof node === "string" ? node : undefined;
}

export function hasKey(key: string): boolean {
  return lookup(catalogs.en, key) !== undefined;
}

export function translate(key: string, params: Record<string, string | number> = {}, language: Language = locale.value): string {
  const template = lookup(catalogs[language], key) ?? lookup(catalogs.en, key) ?? key;
  return template.replace(/\{(\w+)\}/g, (match, name: string) => (name in params ? String(params[name]) : match));
}

export function useI18n() {
  const intlLocale = computed(() => (locale.value === "id" ? "id-ID" : "en-US"));
  return {
    locale,
    intlLocale,
    t: (key: string, params?: Record<string, string | number>) => translate(key, params, locale.value),
  };
}

export function flattenKeys(messages: Messages, prefix = ""): string[] {
  return Object.entries(messages).flatMap(([key, value]) => {
    const path = prefix ? `${prefix}.${key}` : key;
    return typeof value === "string" ? [path] : flattenKeys(value, path);
  });
}

export { catalogs };
