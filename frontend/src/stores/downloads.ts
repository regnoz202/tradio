import { computed, reactive, ref } from "vue";
import type { Category, Download, Status } from "../types";

export type StatusFilter = "all" | "downloading" | "paused" | "queued" | "completed" | "failed";
export type SortKey = "newest" | "oldest" | "name" | "size" | "progress";

export interface Filter {
  status: StatusFilter;
  category: Category | null;
}

const items = reactive(new Map<string, Download>());
const removed = new Set<string>();
const selected = reactive(new Set<string>());
const filter = reactive<Filter>({ status: "all", category: null });
const search = ref("");
const sortKey = ref<SortKey>("newest");
const focusId = ref<string | null>(null);

const statusGroups: Record<Exclude<StatusFilter, "all">, Status[]> = {
  downloading: ["probing", "downloading"],
  paused: ["paused"],
  queued: ["queued"],
  completed: ["completed"],
  failed: ["failed"],
};

function matchesStatus(d: Download, status: StatusFilter): boolean {
  return status === "all" || statusGroups[status].includes(d.status);
}

function progressOf(d: Download): number {
  return d.size > 0 ? d.downloaded / d.size : 0;
}

const comparators: Record<SortKey, (a: Download, b: Download) => number> = {
  newest: (a, b) => b.addedAt.localeCompare(a.addedAt),
  oldest: (a, b) => a.addedAt.localeCompare(b.addedAt),
  name: (a, b) => a.fileName.localeCompare(b.fileName, undefined, { sensitivity: "base" }),
  size: (a, b) => b.size - a.size,
  progress: (a, b) => progressOf(b) - progressOf(a),
};

function setAll(list: Download[]): void {
  items.clear();
  for (const d of list) {
    if (!removed.has(d.id)) {
      items.set(d.id, d);
    }
  }
  pruneSelection();
}

function upsert(d: Download): void {
  if (removed.has(d.id)) {
    return;
  }
  items.set(d.id, d);
}

function applyProgress(list: Download[]): void {
  for (const d of list) {
    if (items.has(d.id)) {
      items.set(d.id, d);
    }
  }
}

function remove(id: string): void {
  removed.add(id);
  items.delete(id);
  selected.delete(id);
  if (focusId.value === id) {
    focusId.value = null;
  }
}

function pruneSelection(): void {
  for (const id of [...selected]) {
    if (!items.has(id)) {
      selected.delete(id);
    }
  }
}

const all = computed(() => [...items.values()]);

const visible = computed(() => {
  const query = search.value.trim().toLowerCase();
  return all.value
    .filter((d) => matchesStatus(d, filter.status))
    .filter((d) => filter.category === null || d.category === filter.category)
    .filter((d) => !query || d.fileName.toLowerCase().includes(query))
    .sort(comparators[sortKey.value]);
});

const counts = computed(() => {
  const result: Record<StatusFilter, number> = { all: 0, downloading: 0, paused: 0, queued: 0, completed: 0, failed: 0 };
  for (const d of all.value) {
    result.all++;
    for (const [group, statuses] of Object.entries(statusGroups)) {
      if (statuses.includes(d.status)) {
        result[group as StatusFilter]++;
      }
    }
  }
  return result;
});

const categoryCounts = computed(() => {
  const result: Record<Category, number> = { Video: 0, Music: 0, Documents: 0, Archives: 0, Programs: 0, Other: 0 };
  for (const d of all.value) {
    result[d.category in result ? d.category : "Other"]++;
  }
  return result;
});

const running = computed(() => all.value.filter((d) => d.status === "downloading" || d.status === "probing"));

const totalSpeed = computed(() => running.value.reduce((sum, d) => sum + d.speed, 0));

const connectionsOpen = computed(() => running.value.reduce((sum, d) => sum + d.activeConnections, 0));

function isSameDay(iso: string, now: Date): boolean {
  if (!iso) {
    return false;
  }
  const date = new Date(iso);
  return date.getFullYear() === now.getFullYear() && date.getMonth() === now.getMonth() && date.getDate() === now.getDate();
}

function completedOn(now: Date): { count: number; bytes: number } {
  let count = 0;
  let bytes = 0;
  for (const d of all.value) {
    if (d.status === "completed" && isSameDay(d.completedAt, now)) {
      count++;
      bytes += Math.max(0, d.size);
    }
  }
  return { count, bytes };
}

function findActiveByUrl(url: string): Download | undefined {
  return all.value.find((d) => d.url === url && d.status !== "completed" && d.status !== "failed");
}

function toggleSelected(id: string): void {
  if (selected.has(id)) {
    selected.delete(id);
  } else {
    selected.add(id);
  }
}

function setSelection(ids: string[]): void {
  selected.clear();
  ids.forEach((id) => selected.add(id));
}

function reset(): void {
  items.clear();
  removed.clear();
  selected.clear();
  filter.status = "all";
  filter.category = null;
  search.value = "";
  sortKey.value = "newest";
  focusId.value = null;
}

export function useDownloads() {
  return {
    items,
    selected,
    filter,
    search,
    sortKey,
    focusId,
    all,
    visible,
    counts,
    categoryCounts,
    totalSpeed,
    connectionsOpen,
    setAll,
    upsert,
    applyProgress,
    remove,
    completedOn,
    findActiveByUrl,
    toggleSelected,
    setSelection,
    reset,
    get: (id: string) => items.get(id),
  };
}
