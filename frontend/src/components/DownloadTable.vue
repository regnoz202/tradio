<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { Download, MenuAction } from "../types";
import type { SortKey } from "../stores/downloads";
import DownloadRow from "./DownloadRow.vue";
import RowMenu from "./RowMenu.vue";
import AppIcon from "./icons/AppIcon.vue";
import { useI18n } from "../i18n/useI18n";

const props = defineProps<{
  title: string;
  downloads: Download[];
  selected: Set<string>;
  focusId: string | null;
  sortKey: SortKey;
  emptyText: string;
}>();

const emit = defineEmits<{
  "update:sortKey": [key: SortKey];
  toggleSelect: [id: string];
  selectAll: [ids: string[]];
  open: [download: Download];
  activate: [download: Download];
  action: [download: Download, action: MenuAction];
}>();

const { t } = useI18n();
const menu = ref<{ download: Download; x: number; y: number } | null>(null);
const body = ref<HTMLElement | null>(null);

const allSelected = computed(() => props.downloads.length > 0 && props.downloads.every((d) => props.selected.has(d.id)));

const sortKeys: SortKey[] = ["newest", "oldest", "name", "size", "progress"];

function toggleAll(): void {
  emit("selectAll", allSelected.value ? [] : props.downloads.map((d) => d.id));
}

function openMenu(download: Download, event: MouseEvent | KeyboardEvent): void {
  if (event instanceof MouseEvent && event.clientX > 0) {
    menu.value = { download, x: event.clientX, y: event.clientY };
    return;
  }
  const rect = (event.target as HTMLElement).getBoundingClientRect();
  menu.value = { download, x: rect.left, y: rect.bottom };
}

watch(
  () => props.focusId,
  async (id) => {
    if (!id) {
      return;
    }
    await nextTick();
    body.value?.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`)?.scrollIntoView({ block: "nearest" });
  },
);
</script>

<template>
  <section class="card table-card">
    <header class="table-head">
      <h2 class="table-title">{{ title }}</h2>
      <span class="table-count">{{ t("table.files", { count: downloads.length }) }}</span>
      <label class="sort">
        <span>{{ t("table.sortBy") }}</span>
        <select class="select sort-select" :value="sortKey" @change="emit('update:sortKey', ($event.target as HTMLSelectElement).value as SortKey)">
          <option v-for="key in sortKeys" :key="key" :value="key">{{ t(`sort.${key}`) }}</option>
        </select>
      </label>
    </header>
    <div ref="body" class="table-scroll">
      <table class="table">
        <thead>
          <tr>
            <th class="col-check">
              <input type="checkbox" :checked="allSelected" :aria-label="t('table.selectAll')" :disabled="downloads.length === 0" @change="toggleAll" />
            </th>
            <th><span class="th"><AppIcon name="file" :size="15" />{{ t("table.fileName") }}</span></th>
            <th class="col-progress"><span class="th"><AppIcon name="percent" :size="15" />{{ t("table.progress") }}</span></th>
            <th class="col-num"><span class="th end"><AppIcon name="speed" :size="15" />{{ t("table.speed") }}</span></th>
            <th class="col-num"><span class="th end"><AppIcon name="hourglass" :size="15" />{{ t("table.timeLeft") }}</span></th>
            <th class="col-status"><span class="th"><AppIcon name="info" :size="15" />{{ t("table.status") }}</span></th>
          </tr>
        </thead>
        <tbody v-if="downloads.length">
          <DownloadRow
            v-for="d in downloads"
            :key="d.id"
            :download="d"
            :selected="selected.has(d.id)"
            :focused="focusId === d.id"
            @toggle-select="emit('toggleSelect', d.id)"
            @open="emit('open', d)"
            @activate="emit('activate', d)"
            @menu="openMenu(d, $event)"
          />
        </tbody>
      </table>
      <p v-if="!downloads.length" class="empty">{{ emptyText }}</p>
    </div>
    <RowMenu
      v-if="menu"
      :download="menu.download"
      :x="menu.x"
      :y="menu.y"
      @action="(action) => menu && emit('action', menu.download, action)"
      @close="menu = null"
    />
  </section>
</template>

<style scoped>
.table-card {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
  overflow: hidden;
}

.table-head {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px 20px;
}

.table-title {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}

.table-count {
  color: var(--text-muted);
  font-size: 13px;
}

.sort {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--text-secondary);
  font-size: 13px;
}

.sort-select {
  height: 36px;
}

.table-scroll {
  overflow: auto;
  flex: 1;
  min-height: 0;
}

.table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}

thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--bg-card-header);
  color: var(--text-secondary);
  font-weight: 400;
  text-align: left;
  padding: 12px;
  white-space: nowrap;
}

.th {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.th.end {
  justify-content: flex-end;
  width: 100%;
}

.col-check {
  width: 44px;
  padding-left: 18px !important;
}

.col-progress {
  width: 220px;
}

.col-num {
  width: 110px;
}

.col-status {
  width: 170px;
}

.empty {
  margin: 0;
  padding: 64px 24px;
  text-align: center;
  color: var(--text-muted);
}
</style>
