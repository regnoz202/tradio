import type { Download } from "./types";
import { downloadsApi, errorKeyOf } from "./services/api";
import { useToasts } from "./stores/toasts";
import { useDownloads } from "./stores/downloads";
import { translate } from "./i18n/useI18n";
import { errorMessage } from "./utils/errors";
import { askConfirm } from "./controller";
import { navigate, route } from "./router";

async function run(task: () => Promise<unknown>): Promise<void> {
  try {
    await task();
  } catch (error) {
    useToasts().push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

export function canPause(d: Download): boolean {
  return d.status === "downloading" || d.status === "probing" || d.status === "queued";
}

export function canResume(d: Download): boolean {
  return d.status === "paused";
}

export function canRetry(d: Download): boolean {
  return d.status === "failed" && d.errorCode !== "state_corrupt" && d.errorCode !== "source_changed" && d.errorCode !== "part_file_missing";
}

export function canRestart(d: Download): boolean {
  return (d.status === "failed" || d.status === "paused") && d.errorCode !== "state_corrupt";
}

export const pause = (d: Download) => run(() => downloadsApi.pause(d.id));
export const resume = (d: Download) => run(() => downloadsApi.resume(d.id));
export const retry = (d: Download) => run(() => downloadsApi.retry(d.id));
export const restart = (d: Download) => run(() => downloadsApi.restartFromZero(d.id));
export const startNow = (d: Download) => run(() => downloadsApi.start(d.id));
export const openFile = (d: Download) => run(() => downloadsApi.openFile(d.id));
export const reveal = (d: Download) => run(() => downloadsApi.revealInFolder(d.id));

export function toggle(d: Download): Promise<void> {
  if (canResume(d)) {
    return resume(d);
  }
  if (canPause(d)) {
    return pause(d);
  }
  return Promise.resolve();
}

export async function copyLink(d: Download): Promise<void> {
  try {
    await navigator.clipboard.writeText(d.url);
    useToasts().push(translate("toast.linkCopied"));
  } catch {
    useToasts().push(translate("errors.unknown"), { tone: "error" });
  }
}

function leaveDetail(id: string): void {
  const current = route.value;
  if (current.name === "detail" && current.id === id) {
    navigate({ name: "list" });
  }
}

function removeNow(d: Download, deleteFile: boolean): Promise<void> {
  return run(async () => {
    await downloadsApi.cancel(d.id, deleteFile);
    useDownloads().remove(d.id);
    leaveDetail(d.id);
  });
}

export function confirmRemove(d: Download, deleteFile: boolean): void {
  const running = d.status !== "completed" && d.downloaded > 0 && deleteFile;
  askConfirm({
    title: translate(running ? "confirm.cancelTitle" : deleteFile ? "confirm.removeDeleteTitle" : "confirm.removeTitle"),
    body: translate(running ? "confirm.cancelBody" : deleteFile ? "confirm.removeDeleteBody" : "confirm.removeBody", { name: d.fileName }),
    confirmLabel: translate(running ? "confirm.cancelDownload" : deleteFile ? "confirm.delete" : "confirm.remove"),
    cancelLabel: translate(running ? "confirm.keepDownloading" : "confirm.keep"),
    danger: deleteFile,
    onConfirm: () => void removeNow(d, deleteFile),
  });
}

export function cancelDownload(d: Download): void {
  if (d.downloaded > 0) {
    confirmRemove(d, true);
    return;
  }
  void removeNow(d, true);
}

export async function forSelection(ids: string[], action: (d: Download) => Promise<void>, filter: (d: Download) => boolean): Promise<void> {
  const downloads = useDownloads();
  for (const id of ids) {
    const d = downloads.get(id);
    if (d && filter(d)) {
      await action(d);
    }
  }
}

export const pauseAll = () => run(() => downloadsApi.pauseAll());
export const resumeAll = () => run(() => downloadsApi.resumeAll());
