import type { Backend } from "./controller";
import { downloadsApi, settingsApi, systemApi } from "./services/api";

export const backend: Backend = {
  listDownloads: downloadsApi.list,
  addMany: downloadsApi.addMany,
  cancel: downloadsApi.cancel,
  loadSettings: settingsApi.get,
  saveSettings: settingsApi.save,
  pendingPrompt: systemApi.pendingClipboardPrompt,
  takeOpenAddUrl: systemApi.takeOpenAddUrl,
};
