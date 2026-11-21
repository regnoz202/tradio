import type { Category } from "../types";
import { extensionOf } from "./url";

const extensions: Record<Exclude<Category, "Other">, string[]> = {
  Video: ["mp4", "mkv", "webm", "mov", "avi", "m4v"],
  Music: ["mp3", "flac", "wav", "aac", "ogg", "m4a", "opus"],
  Documents: ["pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "csv", "epub", "md", "odt", "ods"],
  Archives: ["zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst"],
  Programs: ["exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage", "apk", "iso"],
};

export function categoryFor(fileName: string): Category {
  const ext = extensionOf(fileName);
  for (const [category, list] of Object.entries(extensions)) {
    if (list.includes(ext)) {
      return category as Category;
    }
  }
  return "Other";
}

export function categoryColor(category: string): string {
  const key = category.toLowerCase();
  return `var(--cat-${key === "" ? "other" : key})`;
}

export function badgeLabel(fileName: string): string {
  const ext = extensionOf(fileName);
  return ext ? ext.slice(0, 4).toUpperCase() : "FILE";
}

export function joinPath(directory: string, name: string): string {
  if (!directory) {
    return name;
  }
  const separator = directory.includes("\\") && !directory.includes("/") ? "\\" : "/";
  return directory.endsWith(separator) ? directory + name : directory + separator + name;
}

export function baseName(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : path;
}
