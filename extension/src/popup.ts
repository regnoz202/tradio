import { browserApi } from "./browserApi";
import type { StatusReport } from "./handoff";
import { parseExcludeList } from "./logic";
import type { ExtensionSettings } from "./logic";

const api = browserApi();

function element<T extends HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) {
    throw new Error(`missing element ${id}`);
  }
  return found as T;
}

function message(name: string, substitution?: string): string {
  return api.i18n.getMessage(name, substitution) || name;
}

function localize(): void {
  document.documentElement.lang = api.i18n.getUILanguage().startsWith("id") ? "id" : "en";
  document.querySelectorAll<HTMLElement>("[data-i18n]").forEach((node) => {
    node.textContent = message(node.dataset.i18n ?? "");
  });
  document.querySelectorAll<HTMLInputElement>("[data-i18n-placeholder]").forEach((node) => {
    node.placeholder = message(node.dataset.i18nPlaceholder ?? "");
  });
}

const statusKeys: Record<StatusReport["state"], string> = {
  connected: "statusConnected",
  "not-running": "statusNotRunning",
  "not-paired": "statusNotPaired",
};

async function refreshStatus(): Promise<void> {
  const status = element<HTMLParagraphElement>("status");
  status.textContent = message("statusChecking");
  status.dataset.state = "checking";
  const report = (await api.runtime.sendMessage({ type: "status" })) as StatusReport;
  status.textContent = message(statusKeys[report.state]) + (report.version ? ` · ${report.version}` : "");
  status.dataset.state = report.state;
  const error = element<HTMLParagraphElement>("last-error");
  error.hidden = !report.lastError;
  error.textContent = report.lastError ? message("lastError", report.lastError) : "";
}

async function save(patch: Partial<ExtensionSettings>): Promise<void> {
  await api.runtime.sendMessage({ type: "saveSettings", settings: patch });
  const saved = element<HTMLSpanElement>("saved");
  saved.hidden = false;
  setTimeout(() => {
    saved.hidden = true;
  }, 1500);
}

async function load(): Promise<void> {
  const settings = (await api.runtime.sendMessage({ type: "settings" })) as ExtensionSettings;
  element<HTMLInputElement>("token").value = settings.token;
  element<HTMLInputElement>("enabled").checked = settings.enabled;
  element<HTMLInputElement>("threshold").value = String(settings.thresholdMB);
  element<HTMLTextAreaElement>("exclude").value = settings.exclude.join("\n");
}

function wire(): void {
  element<HTMLButtonElement>("save-token").addEventListener("click", async () => {
    await save({ token: element<HTMLInputElement>("token").value });
    await refreshStatus();
  });
  element<HTMLButtonElement>("test").addEventListener("click", () => void refreshStatus());
  element<HTMLInputElement>("enabled").addEventListener("change", (event) => void save({ enabled: (event.target as HTMLInputElement).checked }));
  element<HTMLInputElement>("threshold").addEventListener("change", (event) => {
    const value = Number((event.target as HTMLInputElement).value);
    void save({ thresholdMB: Number.isFinite(value) && value >= 0 ? value : 1 });
  });
  element<HTMLTextAreaElement>("exclude").addEventListener("change", (event) => {
    void save({ exclude: parseExcludeList((event.target as HTMLTextAreaElement).value) });
  });
  element<HTMLButtonElement>("dismiss-error").addEventListener("click", async () => {
    await api.runtime.sendMessage({ type: "clearError" });
    element<HTMLParagraphElement>("last-error").hidden = true;
  });
}

localize();
wire();
void load().then(refreshStatus);
