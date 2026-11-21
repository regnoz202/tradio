const byteUnits = ["B", "kB", "MB", "GB", "TB", "PB"];

const durationUnits: Record<string, { h: string; min: string; s: string }> = {
  en: { h: "h", min: "min", s: "s" },
  id: { h: "j", min: "mnt", s: "dtk" },
};

export const unknownValue = "—";

function numberFormat(locale: string, digits: number): Intl.NumberFormat {
  return new Intl.NumberFormat(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

export function splitBytes(bytes: number): { value: number; unit: string } {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return { value: Number.NaN, unit: "" };
  }
  let value = bytes;
  let index = 0;
  while (value >= 1000 && index < byteUnits.length - 1) {
    value /= 1000;
    index++;
  }
  return { value, unit: byteUnits[index] };
}

function fractionDigits(value: number, unit: string): number {
  if (unit === "B") {
    return 0;
  }
  return value >= 100 ? 0 : value >= 10 ? 1 : 2;
}

export function formatBytesParts(bytes: number, locale: string): { value: string; unit: string } {
  const { value, unit } = splitBytes(bytes);
  if (Number.isNaN(value)) {
    return { value: unknownValue, unit: "" };
  }
  return { value: numberFormat(locale, fractionDigits(value, unit)).format(value), unit };
}

export function formatBytes(bytes: number, locale: string): string {
  const parts = formatBytesParts(bytes, locale);
  return parts.unit ? `${parts.value} ${parts.unit}` : parts.value;
}

export function formatSpeedParts(bytesPerSecond: number, locale: string): { value: string; unit: string } {
  if (!Number.isFinite(bytesPerSecond) || bytesPerSecond < 0) {
    return { value: unknownValue, unit: "" };
  }
  const { value, unit } = splitBytes(bytesPerSecond);
  return { value: numberFormat(locale, unit === "B" ? 0 : 1).format(value), unit: `${unit}/s` };
}

export function formatSpeed(bytesPerSecond: number, locale: string): string {
  const parts = formatSpeedParts(bytesPerSecond, locale);
  return parts.unit ? `${parts.value} ${parts.unit}` : parts.value;
}

export function formatEta(seconds: number, locale: string): string {
  if (!Number.isFinite(seconds) || seconds < 0) {
    return unknownValue;
  }
  const units = durationUnits[locale] ?? durationUnits.en;
  const total = Math.round(seconds);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  if (hours > 0) {
    return `${hours} ${units.h} ${minutes} ${units.min}`;
  }
  if (minutes > 0) {
    return `${minutes} ${units.min} ${secs} ${units.s}`;
  }
  return `${secs} ${units.s}`;
}

export function formatPercent(done: number, total: number, locale: string): string {
  if (!Number.isFinite(total) || total <= 0) {
    return total === 0 && done === 0 ? `${numberFormat(locale, 0).format(100)}%` : unknownValue;
  }
  const ratio = Math.min(1, Math.max(0, done / total));
  return `${numberFormat(locale, 0).format(Math.floor(ratio * 100))}%`;
}

export function progressRatio(done: number, total: number): number {
  if (!Number.isFinite(total) || total <= 0) {
    return 0;
  }
  return Math.min(1, Math.max(0, done / total));
}

export function formatDateTime(iso: string, locale: string): string {
  if (!iso) {
    return unknownValue;
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return unknownValue;
  }
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }).format(date);
}

export function formatInteger(value: number, locale: string): string {
  return numberFormat(locale, 0).format(value);
}
