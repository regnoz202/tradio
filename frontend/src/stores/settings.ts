import { ref } from "vue";
import type { Settings } from "../types";
import { setLocale } from "../i18n/useI18n";

export interface SettingsBackend {
  get: () => Promise<Settings>;
  save: (next: Settings) => Promise<Settings>;
}

const current = ref<Settings | null>(null);

function apply(next: Settings): void {
  current.value = next;
  setLocale(next.language);
  if (typeof document !== "undefined") {
    document.documentElement.dataset.density = next.rowDensity;
  }
}

async function load(backend: SettingsBackend): Promise<Settings> {
  const loaded = await backend.get();
  apply(loaded);
  return loaded;
}

async function update(backend: SettingsBackend, patch: Partial<Settings>): Promise<Settings> {
  if (!current.value) {
    throw new Error("errors.unknown");
  }
  const previous = current.value;
  const optimistic = { ...previous, ...patch };
  apply(optimistic);
  try {
    const saved = await backend.save(optimistic);
    apply(saved);
    return saved;
  } catch (error) {
    apply(previous);
    throw error;
  }
}

export function useSettings() {
  return { current, apply, load, update };
}
