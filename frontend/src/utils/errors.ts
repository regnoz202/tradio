import { hasKey, translate } from "../i18n/useI18n";

export interface ErrorContext {
  folder?: string;
  needed?: string;
}

export function errorKeyForCode(code: string): string {
  if (!code) {
    return "";
  }
  const key = code.startsWith("errors.") ? code : `errors.${code}`;
  if (hasKey(key)) {
    return key;
  }
  return /^errors\.http_\d+$/.test(key) ? "errors.http_other" : "errors.unknown";
}

export function errorMessage(code: string, context: ErrorContext = {}): string {
  const key = errorKeyForCode(code);
  if (!key) {
    return "";
  }
  const httpCode = code.replace(/^errors\./, "").replace(/^http_/, "");
  return translate(key, { folder: context.folder ?? "", needed: context.needed ?? "", code: httpCode });
}

export function errorKeyOf(error: unknown): string {
  const message = error instanceof Error ? error.message : typeof error === "string" ? error : "";
  const match = /errors\.[a-z0-9_]+/.exec(message);
  return match ? match[0] : "errors.unknown";
}
