export type Status = "queued" | "probing" | "downloading" | "paused" | "completed" | "failed" | "canceled";

export type Category = "Video" | "Music" | "Documents" | "Archives" | "Programs" | "Other";

export const categories: Category[] = ["Video", "Music", "Documents", "Archives", "Programs", "Other"];

export type SegmentState = "active" | "finished" | "retrying" | "waiting";

export interface Segment {
  start: number;
  current: number;
  end: number;
  state: SegmentState;
  speed: number;
  retryInSeconds: number;
}

export interface Download {
  id: string;
  url: string;
  displayUrl: string;
  fileName: string;
  directory: string;
  category: Category;
  status: Status;
  size: number;
  downloaded: number;
  speed: number;
  etaSeconds: number;
  segments: Segment[];
  activeConnections: number;
  maxConnections: number;
  errorCode: string;
  addedAt: string;
  completedAt: string;
  resumable: boolean;
  protocol: string;
  openFolderWhenDone: boolean;
}

export interface ProbeResult {
  url: string;
  finalUrl: string;
  fileName: string;
  contentType: string;
  category: string;
  size: number;
  resumable: boolean;
  directory: string;
  errorCode: string;
}

export interface AddRequest {
  url: string;
  fileName: string;
  directory: string;
  category: string;
  connections: number;
  openFolderWhenDone: boolean;
  startNow: boolean;
}

export interface AddResult {
  url: string;
  id: string;
  duplicate: boolean;
  errorCode: string;
}

export interface ClipboardPrompt {
  url: string;
  fileName: string;
  host: string;
}

export type Language = "en" | "id";

export interface Settings {
  language: Language;
  downloadRoot: string;
  sortIntoCategoryFolders: boolean;
  closeToTray: boolean;
  launchAtLogin: boolean;
  notifyOnComplete: boolean;
  resumeOnStart: boolean;
  maxConnections: number;
  maxConcurrentDownloads: number;
  speedLimitEnabled: boolean;
  speedLimitMBps: number;
  retryCount: number;
  readTimeoutSeconds: number;
  pasteStartsDownload: boolean;
  clipboardDetection: boolean;
  extensionEnabled: boolean;
  extensionPort: number;
  focusOnCapture: boolean;
  rowDensity: "comfortable" | "compact";
  theme: "dark";
}

export const activeStatuses: Status[] = ["queued", "probing", "downloading", "paused"];

export type MenuAction = "open" | "reveal" | "copy" | "pause" | "resume" | "retry" | "restart" | "startNow" | "remove" | "removeDelete";

export interface MoveResult {
  moved: number;
  failed: number;
}
