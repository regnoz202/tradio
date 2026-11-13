import { DownloadService, SettingsService, SystemService } from "../../bindings/github.com/regnoz202/tradio/internal/app";
import type { AddRequest, AddResult, ClipboardPrompt, Download, ProbeResult, Settings } from "../types";

export const downloadsApi = {
  list: async (): Promise<Download[]> => (await DownloadService.List()) as Download[],
  get: async (id: string): Promise<Download> => (await DownloadService.Get(id)) as Download,
  probe: async (url: string): Promise<ProbeResult> => (await DownloadService.Probe(url)) as ProbeResult,
  add: (request: AddRequest): Promise<string> => DownloadService.Add(request),
  addMany: async (urls: string[]): Promise<AddResult[]> => (await DownloadService.AddMany(urls)) as AddResult[],
  start: (id: string): Promise<void> => DownloadService.Start(id),
  pause: (id: string): Promise<void> => DownloadService.Pause(id),
  resume: (id: string): Promise<void> => DownloadService.Resume(id),
  cancel: (id: string, deleteFile: boolean): Promise<void> => DownloadService.Cancel(id, deleteFile),
  retry: (id: string): Promise<void> => DownloadService.Retry(id),
  restartFromZero: (id: string): Promise<void> => DownloadService.RestartFromZero(id),
  pauseAll: (): Promise<void> => DownloadService.PauseAll(),
  resumeAll: (): Promise<void> => DownloadService.ResumeAll(),
  openFile: (id: string): Promise<void> => DownloadService.OpenFile(id),
  revealInFolder: (id: string): Promise<void> => DownloadService.RevealInFolder(id),
};

export const settingsApi = {
  get: async (): Promise<Settings> => (await SettingsService.Get()) as Settings,
  save: async (next: Settings): Promise<Settings> => (await SettingsService.Save(next)) as Settings,
  chooseFolder: (): Promise<string> => SettingsService.ChooseFolder(),
  defaultDownloadRoot: (): Promise<string> => SettingsService.DefaultDownloadRoot(),
  pairingToken: (): Promise<string> => SettingsService.PairingToken(),
  resetPairing: (): Promise<string> => SettingsService.ResetPairing(),
  extensionConnected: (): Promise<boolean> => SettingsService.ExtensionConnected(),
};

export const systemApi = {
  clipboardText: (): Promise<string> => SystemService.ClipboardText(),
  appVersion: (): Promise<string> => SystemService.AppVersion(),
  pendingClipboardPrompt: async (): Promise<ClipboardPrompt | null> => (await SystemService.PendingClipboardPrompt()) as ClipboardPrompt | null,
  takeOpenAddUrl: (): Promise<boolean> => SystemService.TakeOpenAddURL(),
  dismissClipboardUrl: (url: string): Promise<void> => SystemService.DismissClipboardURL(url),
  quit: (): Promise<void> => SystemService.Quit(),
};

export function errorKeyOf(error: unknown): string {
  const message = error instanceof Error ? error.message : typeof error === "string" ? error : "";
  const match = /errors\.[a-z0-9_]+/.exec(message);
  return match ? match[0] : "errors.unknown";
}
