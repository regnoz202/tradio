import type { MoveResult } from "./types";
import { useDownloads } from "./stores/downloads";
import { useToasts } from "./stores/toasts";
import { translate } from "./i18n/useI18n";
import { errorKeyOf, errorMessage } from "./utils/errors";
import { isWithin, samePath } from "./utils/paths";
import { askConfirm } from "./controller";

export interface RootChange {
  saveRoot: (root: string) => Promise<void>;
  move: (oldRoot: string, newRoot: string) => Promise<MoveResult>;
}

export function downloadsUnder(root: string): number {
  return useDownloads().all.value.filter((d) => isWithin(d.directory, root)).length;
}

export async function changeDownloadRoot(oldRoot: string, newRoot: string, deps: RootChange): Promise<void> {
  if (!newRoot || samePath(oldRoot, newRoot)) {
    return;
  }
  await deps.saveRoot(newRoot);
  const count = downloadsUnder(oldRoot);
  if (count === 0) {
    return;
  }
  askConfirm({
    title: translate("settings.moveTitle"),
    body: translate("settings.moveBody", { count, from: oldRoot, to: newRoot }),
    confirmLabel: translate("settings.moveConfirm"),
    cancelLabel: translate("settings.moveKeep"),
    danger: false,
    onConfirm: () => void moveDownloads(oldRoot, newRoot, deps),
  });
}

export async function moveDownloads(oldRoot: string, newRoot: string, deps: RootChange): Promise<void> {
  const toasts = useToasts();
  toasts.push(translate("toast.moving"));
  try {
    const result = await deps.move(oldRoot, newRoot);
    if (result.failed > 0) {
      toasts.push(translate("toast.moveFailed", { count: result.failed }), { tone: "error" });
    } else {
      toasts.push(translate("toast.moved", { count: result.moved }));
    }
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}
