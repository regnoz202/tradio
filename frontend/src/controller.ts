import { reactive } from "vue";
import type { AddResult, Download, Settings } from "./types";
import { useDownloads } from "./stores/downloads";
import { useSettings } from "./stores/settings";
import { useToasts } from "./stores/toasts";
import { usePrompts } from "./stores/prompts";
import { parseUrls } from "./utils/url";
import { translate } from "./i18n/useI18n";
import { errorMessage } from "./utils/errors";
import { navigate } from "./router";

export interface Backend {
  listDownloads: () => Promise<Download[]>;
  addMany: (urls: string[]) => Promise<AddResult[]>;
  cancel: (id: string, deleteFile: boolean) => Promise<void>;
  loadSettings: () => Promise<Settings>;
  saveSettings: (next: Settings) => Promise<Settings>;
  pendingPrompt: () => Promise<{ url: string; fileName: string; host: string } | null>;
  takeOpenAddUrl: () => Promise<boolean>;
}

export interface AddDialogState {
  open: boolean;
  text: string;
}

export interface ConfirmState {
  open: boolean;
  title: string;
  body: string;
  confirmLabel: string;
  cancelLabel: string;
  danger: boolean;
  onConfirm: (() => void) | null;
}

export const addDialog = reactive<AddDialogState>({ open: false, text: "" });

export const confirmState = reactive<ConfirmState>({
  open: false, title: "", body: "", confirmLabel: "", cancelLabel: "", danger: false, onConfirm: null,
});

export function openAddDialog(text = ""): void {
  addDialog.text = text;
  addDialog.open = true;
}

export function closeAddDialog(): void {
  addDialog.open = false;
  addDialog.text = "";
}

export function askConfirm(options: Omit<ConfirmState, "open">): void {
  Object.assign(confirmState, options, { open: true });
}

export function closeConfirm(): void {
  confirmState.open = false;
  confirmState.onConfirm = null;
}

export async function initialize(backend: Backend): Promise<void> {
  const downloads = useDownloads();
  const settings = useSettings();
  const prompts = usePrompts();
  await settings.load({ get: backend.loadSettings, save: backend.saveSettings });
  downloads.setAll(await backend.listDownloads());
  const pending = await backend.pendingPrompt();
  if (pending) {
    prompts.show(pending);
  }
  if (await backend.takeOpenAddUrl()) {
    openAddDialog();
  }
}

export function focusDownload(id: string): void {
  const downloads = useDownloads();
  downloads.focusId.value = id;
  downloads.setSelection([id]);
  navigate({ name: "list" });
}

export async function handlePaste(backend: Backend, text: string): Promise<void> {
  const urls = parseUrls(text);
  if (urls.length === 0) {
    return;
  }
  const settings = useSettings().current.value;
  if (settings && !settings.pasteStartsDownload) {
    openAddDialog(urls.join("\n"));
    return;
  }
  await startDownloads(backend, urls);
}

export async function startDownloads(backend: Backend, urls: string[]): Promise<void> {
  const downloads = useDownloads();
  const toasts = useToasts();
  const fresh: string[] = [];
  for (const url of urls) {
    const existing = downloads.findActiveByUrl(url);
    if (existing) {
      toasts.push(translate("toast.alreadyDownloading"));
      focusDownload(existing.id);
    } else {
      fresh.push(url);
    }
  }
  if (fresh.length === 0) {
    return;
  }
  const results = await backend.addMany(fresh);
  reportAddResults(backend, results);
}

function reportAddResults(backend: Backend, results: AddResult[]): void {
  const toasts = useToasts();
  const added = results.filter((r) => r.id && !r.duplicate && !r.errorCode);
  for (const failed of results.filter((r) => r.errorCode)) {
    toasts.push(errorMessage(failed.errorCode), { tone: "error" });
  }
  for (const duplicate of results.filter((r) => r.duplicate)) {
    toasts.push(translate("toast.alreadyDownloading"));
    focusDownload(duplicate.id);
  }
  if (added.length === 0) {
    return;
  }
  const undo = () => {
    added.forEach((r) => void backend.cancel(r.id, true));
  };
  const message = added.length === 1
    ? translate("toast.downloading", { name: useDownloads().get(added[0].id)?.fileName || added[0].url })
    : translate("toast.addedMany", { count: added.length });
  toasts.push(message, { actionLabel: translate("toast.undo"), action: undo });
}

export function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName;
  return target.isContentEditable || tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
}
