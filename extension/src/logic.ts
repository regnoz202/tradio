export const firstPort = 41733;
export const lastPort = 41742;
export const pingCacheMs = 30_000;

export interface ExtensionSettings {
  token: string;
  enabled: boolean;
  thresholdMB: number;
  exclude: string[];
}

export const defaultSettings: ExtensionSettings = { token: "", enabled: true, thresholdMB: 1, exclude: [] };

export interface DownloadCandidate {
  url: string;
  totalBytes: number;
}

export type SkipReason = "disabled" | "unsupported-url" | "excluded" | "too-small" | "bypassed";

export interface CookieLike {
  name: string;
  value: string;
}

export interface DownloadRequestBody {
  url: string;
  referrer: string;
  cookies: string;
  userAgent: string;
  fileName: string;
  fileSize: number;
}

export function isHttpUrl(raw: string): boolean {
  try {
    const url = new URL(raw);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

export function hostMatches(hostname: string, rule: string): boolean {
  const domain = rule.trim().toLowerCase().replace(/^\*?\./, "");
  if (!domain) {
    return false;
  }
  const host = hostname.toLowerCase();
  return host === domain || host.endsWith(`.${domain}`);
}

export function skipReason(settings: ExtensionSettings, item: DownloadCandidate, bypass: ReadonlySet<string>): SkipReason | null {
  if (!settings.enabled) {
    return "disabled";
  }
  if (!isHttpUrl(item.url)) {
    return "unsupported-url";
  }
  if (bypass.has(item.url)) {
    return "bypassed";
  }
  const host = new URL(item.url).hostname;
  if (settings.exclude.some((rule) => hostMatches(host, rule))) {
    return "excluded";
  }
  const threshold = Math.max(0, settings.thresholdMB) * 1_000_000;
  if (item.totalBytes > 0 && item.totalBytes < threshold) {
    return "too-small";
  }
  return null;
}

export function shouldIntercept(settings: ExtensionSettings, item: DownloadCandidate, bypass: ReadonlySet<string> = new Set()): boolean {
  return skipReason(settings, item, bypass) === null;
}

export function formatCookieHeader(cookies: CookieLike[]): string {
  return cookies
    .filter((c) => c.name !== "")
    .map((c) => `${c.name}=${c.value}`)
    .join("; ");
}

export function baseName(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : "";
}

export function buildRequestBody(input: {
  url: string;
  referrer?: string;
  cookies: CookieLike[];
  userAgent: string;
  fileName?: string;
  fileSize?: number;
}): DownloadRequestBody {
  return {
    url: input.url,
    referrer: input.referrer ?? "",
    cookies: formatCookieHeader(input.cookies),
    userAgent: input.userAgent,
    fileName: baseName(input.fileName ?? ""),
    fileSize: input.fileSize && input.fileSize > 0 ? input.fileSize : 0,
  };
}

export function parseExcludeList(text: string): string[] {
  const seen = new Set<string>();
  for (const line of text.split(/[\r\n,]+/)) {
    const domain = line.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/\/.*$/, "");
    if (domain) {
      seen.add(domain);
    }
  }
  return [...seen];
}

export function normalizeSettings(raw: Partial<ExtensionSettings> | undefined): ExtensionSettings {
  const threshold = Number(raw?.thresholdMB);
  return {
    token: typeof raw?.token === "string" ? raw.token.trim() : "",
    enabled: raw?.enabled !== false,
    thresholdMB: Number.isFinite(threshold) && threshold >= 0 ? threshold : defaultSettings.thresholdMB,
    exclude: Array.isArray(raw?.exclude) ? raw.exclude.filter((d): d is string => typeof d === "string") : [],
  };
}

export function portCandidates(remembered: number | null): number[] {
  const all: number[] = [];
  for (let port = firstPort; port <= lastPort; port++) {
    all.push(port);
  }
  if (remembered && all.includes(remembered)) {
    return [remembered, ...all.filter((p) => p !== remembered)];
  }
  return all;
}
