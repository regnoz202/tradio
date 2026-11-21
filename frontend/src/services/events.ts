import { Events } from "@wailsio/runtime";
import type { ClipboardPrompt, Download, Settings } from "../types";

export const eventNames = {
  progress: "downloads:progress",
  added: "downloads:added",
  status: "downloads:status",
  completed: "downloads:completed",
  failed: "downloads:failed",
  removed: "downloads:removed",
  focus: "downloads:focus",
  clipboardUrl: "capture:clipboard-url",
  settingsChanged: "settings:changed",
  openAddUrl: "ui:open-add-url",
} as const;

export interface EventHandlers {
  progress: (downloads: Download[]) => void;
  added: (download: Download) => void;
  status: (download: Download) => void;
  completed: (download: Download) => void;
  failed: (download: Download) => void;
  removed: (id: string) => void;
  focus: (id: string) => void;
  clipboardUrl: (prompt: ClipboardPrompt) => void;
  settingsChanged: (settings: Settings) => void;
  openAddUrl: () => void;
}

type Listener = (event: { data: unknown }) => void;

function on(name: string, listener: Listener): () => void {
  return Events.On(name as never, listener as never);
}

export function subscribe(handlers: EventHandlers): () => void {
  const offs = [
    on(eventNames.progress, (e) => handlers.progress(e.data as Download[])),
    on(eventNames.added, (e) => handlers.added(e.data as Download)),
    on(eventNames.status, (e) => handlers.status(e.data as Download)),
    on(eventNames.completed, (e) => handlers.completed(e.data as Download)),
    on(eventNames.failed, (e) => handlers.failed(e.data as Download)),
    on(eventNames.removed, (e) => handlers.removed(e.data as string)),
    on(eventNames.focus, (e) => handlers.focus(e.data as string)),
    on(eventNames.clipboardUrl, (e) => handlers.clipboardUrl(e.data as ClipboardPrompt)),
    on(eventNames.settingsChanged, (e) => handlers.settingsChanged(e.data as Settings)),
    on(eventNames.openAddUrl, () => handlers.openAddUrl()),
  ];
  return () => offs.forEach((off) => off());
}
