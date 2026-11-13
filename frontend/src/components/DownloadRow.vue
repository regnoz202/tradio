<script setup lang="ts">
import { computed } from "vue";
import type { Download } from "../types";
import FileTypeBadge from "./FileTypeBadge.vue";
import SegmentBar from "./SegmentBar.vue";
import StatusBadge from "./StatusBadge.vue";
import AppIcon from "./icons/AppIcon.vue";
import { useI18n } from "../i18n/useI18n";
import { formatBytes, formatEta, formatPercent, formatSpeed, unknownValue } from "../utils/format";
import { errorMessage } from "../utils/errors";

const props = defineProps<{ download: Download; selected: boolean; focused: boolean }>();
const emit = defineEmits<{
  toggleSelect: [];
  open: [];
  activate: [];
  menu: [event: MouseEvent | KeyboardEvent];
}>();

const { t, intlLocale } = useI18n();

const d = computed(() => props.download);

const subLine = computed(() => {
  const locale = intlLocale.value;
  const item = d.value;
  if (item.status === "failed") {
    return errorMessage(item.errorCode, { folder: item.directory, needed: formatBytes(Math.max(0, item.size - item.downloaded), locale) });
  }
  if (item.status === "probing") {
    return t("download.subChecking");
  }
  const done = formatBytes(item.downloaded, locale);
  if (item.size < 0) {
    return item.downloaded > 0 ? t("download.subUnknown", { done }) : item.status === "queued" ? t("download.subWaiting") : "";
  }
  const total = formatBytes(item.size, locale);
  if (item.status === "completed") {
    return total;
  }
  if (item.status === "downloading") {
    return t("download.subDownloading", { done, total, count: item.activeConnections });
  }
  return t("download.subProgress", { done, total });
});

const percent = computed(() => (d.value.status === "completed" ? formatPercent(1, 1, intlLocale.value) : formatPercent(d.value.downloaded, d.value.size, intlLocale.value)));
const speed = computed(() => (d.value.status === "downloading" ? formatSpeed(d.value.speed, intlLocale.value) : unknownValue));
const eta = computed(() => (d.value.status === "downloading" ? formatEta(d.value.etaSeconds, intlLocale.value) : unknownValue));
</script>

<template>
  <tr
    class="row"
    :class="{ selected, focused }"
    :data-id="d.id"
    tabindex="0"
    @contextmenu.prevent="emit('menu', $event)"
    @dblclick="emit('activate')"
    @keydown.enter.prevent="emit('open')"
    @keydown.shift.f10.prevent="emit('menu', $event)"
  >
    <td class="cell-check">
      <input type="checkbox" :checked="selected" :aria-label="t('table.selectRow', { name: d.fileName })" @change="emit('toggleSelect')" @click.stop />
    </td>
    <td class="cell-file">
      <div class="file-wrap">
        <FileTypeBadge :file-name="d.fileName" :category="d.category" />
        <div class="file-text">
          <button type="button" class="file-name" :title="d.fileName" @click.stop="emit('open')">{{ d.fileName }}</button>
          <p class="file-sub" :class="{ error: d.status === 'failed' }" :title="subLine">{{ subLine }}</p>
        </div>
      </div>
    </td>
    <td class="cell-progress">
      <SegmentBar :segments="d.segments" :status="d.status" :size="d.size" :downloaded="d.downloaded" />
      <span class="percent">{{ percent }}</span>
    </td>
    <td class="cell-num">{{ speed }}</td>
    <td class="cell-num">{{ eta }}</td>
    <td class="cell-status">
      <div class="status-wrap">
        <StatusBadge :status="d.status" />
        <button type="button" class="more" :aria-label="t('menu.label', { name: d.fileName })" @click.stop="emit('menu', $event)">
          <AppIcon name="more" :size="16" />
        </button>
      </div>
    </td>
  </tr>
</template>

<style scoped>
.row td {
  padding: var(--row-padding, 14px) 12px;
  border-top: 1px solid var(--border-row);
  vertical-align: middle;
}

.row:hover td {
  background: rgba(255, 255, 255, 0.015);
}

.row.selected td,
.row.focused td {
  background: var(--accent-row);
}

.row:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--accent-text);
}

.cell-check {
  width: 44px;
  padding-left: 18px !important;
}

.file-wrap {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.file-text {
  min-width: 0;
  flex: 1;
}

.file-name {
  display: block;
  max-width: 100%;
  padding: 0;
  border: 0;
  background: none;
  color: var(--text-primary);
  font-weight: 600;
  text-align: left;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  border-radius: 4px;
}

.file-name:hover {
  color: var(--accent-hover);
}

.file-sub {
  margin: 2px 0 0;
  font-size: 13px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.file-sub.error {
  color: var(--status-failed-text);
}

.cell-progress {
  width: 220px;
}

.cell-progress .percent {
  display: block;
  margin-top: 6px;
  font-size: 13px;
  color: var(--text-secondary);
}

.cell-num {
  width: 110px;
  text-align: right;
  white-space: nowrap;
  color: var(--text-strong);
}

.cell-status {
  white-space: nowrap;
  padding-right: 14px !important;
}

.status-wrap {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  min-width: 0;
}

.more {
  flex: none;
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.more:hover {
  color: var(--text-primary);
  background: var(--bg-chip);
}
</style>
