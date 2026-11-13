import type { Download, Settings } from "../types";

let counter = 0;

export function makeDownload(overrides: Partial<Download> = {}): Download {
  counter++;
  return {
    id: `id-${counter}`,
    url: `https://files.test/file-${counter}.zip`,
    displayUrl: `files.test/file-${counter}.zip`,
    fileName: `file-${counter}.zip`,
    directory: "/home/a/Downloads/Tradio Downloads/Archives",
    category: "Archives",
    status: "queued",
    size: 1000,
    downloaded: 0,
    speed: 0,
    etaSeconds: -1,
    segments: [],
    activeConnections: 0,
    maxConnections: 8,
    errorCode: "",
    addedAt: new Date(2026, 10, 14, 7, 0, counter).toISOString(),
    completedAt: "",
    resumable: true,
    protocol: "HTTPS (HTTP/1.1)",
    openFolderWhenDone: false,
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<Settings> = {}): Settings {
  return {
    language: "en",
    downloadRoot: "/home/a/Downloads/Tradio Downloads",
    sortIntoCategoryFolders: true,
    closeToTray: true,
    launchAtLogin: false,
    notifyOnComplete: true,
    resumeOnStart: true,
    maxConnections: 8,
    maxConcurrentDownloads: 3,
    speedLimitEnabled: false,
    speedLimitMBps: 10,
    retryCount: 5,
    readTimeoutSeconds: 30,
    pasteStartsDownload: true,
    clipboardDetection: true,
    extensionEnabled: true,
    extensionPort: 41733,
    focusOnCapture: false,
    rowDensity: "comfortable",
    theme: "dark",
    ...overrides,
  };
}
