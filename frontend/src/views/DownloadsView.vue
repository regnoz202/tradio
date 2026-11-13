<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from "vue";
import type { Download, MenuAction } from "../types";
import StatCard from "../components/StatCard.vue";
import DownloadTable from "../components/DownloadTable.vue";
import AppIcon from "../components/icons/AppIcon.vue";
import { useDownloads } from "../stores/downloads";
import { useSettings } from "../stores/settings";
import { useI18n } from "../i18n/useI18n";
import { formatBytes, formatInteger, formatSpeed, formatSpeedParts } from "../utils/format";
import { navigate } from "../router";
import { isEditableTarget, openAddDialog, confirmState, addDialog } from "../controller";
import * as actions from "../actions";

const store = useDownloads();
const settings = useSettings().current;
const { t, intlLocale } = useI18n();

const shortcut = navigator.userAgent.includes("Mac") ? "⌘V" : "Ctrl+V";

const title = computed(() => {
  if (store.filter.category) {
    return t(`categories.${store.filter.category.toLowerCase()}`);
  }
  return t(`nav.${store.filter.status}`);
});

const emptyText = computed(() => (store.counts.value.all === 0 ? t("table.empty", { shortcut }) : t("table.emptyFiltered")));

const speedParts = computed(() => formatSpeedParts(store.totalSpeed.value, intlLocale.value));

const speedSub = computed(() => {
  const s = settings.value;
  if (!s || !s.speedLimitEnabled) {
    return t("stats.noSpeedLimit");
  }
  return t("stats.limitedTo", { speed: formatSpeed(s.speedLimitMBps * 1_000_000, intlLocale.value) });
});

const today = computed(() => store.completedOn(new Date()));

const selectedIds = computed(() => [...store.selected]);

function targets(): string[] {
  return selectedIds.value.length ? selectedIds.value : [];
}

async function resumeClick(): Promise<void> {
  const ids = targets();
  if (ids.length === 0) {
    await actions.resumeAll();
    return;
  }
  await actions.forSelection(ids, actions.resume, actions.canResume);
}

async function pauseClick(): Promise<void> {
  const ids = targets();
  if (ids.length === 0) {
    await actions.pauseAll();
    return;
  }
  await actions.forSelection(ids, actions.pause, actions.canPause);
}

function openDetail(d: Download): void {
  navigate({ name: "detail", id: d.id });
}

function activate(d: Download): void {
  if (d.status === "completed") {
    void actions.openFile(d);
  }
}

function onAction(d: Download, action: MenuAction): void {
  const handlers: Record<MenuAction, () => unknown> = {
    open: () => actions.openFile(d),
    reveal: () => actions.reveal(d),
    copy: () => actions.copyLink(d),
    pause: () => actions.pause(d),
    resume: () => actions.resume(d),
    retry: () => actions.retry(d),
    restart: () => actions.restart(d),
    startNow: () => actions.startNow(d),
    remove: () => actions.confirmRemove(d, false),
    removeDelete: () => actions.confirmRemove(d, true),
  };
  void handlers[action]();
}

function selectedDownloads(): Download[] {
  return selectedIds.value.map((id) => store.get(id)).filter((d): d is Download => d !== undefined);
}

function onKey(event: KeyboardEvent): void {
  if (addDialog.open || confirmState.open || isEditableTarget(event.target)) {
    return;
  }
  const chosen = selectedDownloads();
  if (event.key === "Delete" && chosen.length === 1) {
    event.preventDefault();
    actions.confirmRemove(chosen[0], false);
  } else if (event.key === " " && chosen.length > 0 && !(event.target instanceof HTMLButtonElement)) {
    event.preventDefault();
    chosen.forEach((d) => void actions.toggle(d));
  }
}

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <div class="view">
    <div class="toolbar">
      <label class="search">
        <AppIcon name="search" :size="17" />
        <span class="visually-hidden">{{ t("toolbar.search") }}</span>
        <input v-model="store.search.value" class="input search-input" type="search" :placeholder="t('toolbar.search')" />
      </label>
      <div class="toolbar-actions">
        <button
          type="button"
          class="btn-round"
          :aria-label="selectedIds.length ? t('toolbar.resumeSelected') : t('toolbar.resumeAll')"
          :title="selectedIds.length ? t('toolbar.resumeSelected') : t('toolbar.resumeAll')"
          @click="resumeClick"
        >
          <AppIcon name="play" :size="16" />
        </button>
        <button
          type="button"
          class="btn-round"
          :aria-label="selectedIds.length ? t('toolbar.pauseSelected') : t('toolbar.pauseAll')"
          :title="selectedIds.length ? t('toolbar.pauseSelected') : t('toolbar.pauseAll')"
          @click="pauseClick"
        >
          <AppIcon name="pause" :size="16" />
        </button>
        <button type="button" class="btn btn-primary" @click="openAddDialog()">
          <AppIcon name="plus" :size="16" />
          {{ t("toolbar.addUrl") }}
        </button>
      </div>
    </div>

    <div class="stats">
      <StatCard icon="speed" :label="t('stats.totalSpeed')" :value="speedParts.value" :unit="speedParts.unit" :sub="speedSub" />
      <StatCard
        icon="download"
        :label="t('stats.downloading')"
        :value="formatInteger(store.counts.value.downloading, intlLocale)"
        :sub="t('stats.connectionsOpen', { count: store.connectionsOpen.value })"
      />
      <StatCard
        icon="clock"
        :label="t('stats.queuedPaused')"
        :value="formatInteger(store.counts.value.paused + store.counts.value.queued, intlLocale)"
        :sub="t('stats.pausedWaiting', { paused: store.counts.value.paused, waiting: store.counts.value.queued })"
      />
      <StatCard
        icon="check"
        :label="t('stats.completedToday')"
        :value="formatInteger(today.count, intlLocale)"
        :sub="t('stats.saved', { size: formatBytes(today.bytes, intlLocale) })"
        :positive="today.count > 0"
      />
    </div>

    <DownloadTable
      v-model:sort-key="store.sortKey.value"
      :title="title"
      :downloads="store.visible.value"
      :selected="store.selected"
      :focus-id="store.focusId.value"
      :empty-text="emptyText"
      @toggle-select="store.toggleSelected"
      @select-all="store.setSelection"
      @open="openDetail"
      @activate="activate"
      @action="onAction"
    />
  </div>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  gap: 18px;
  height: 100%;
  min-height: 0;
}

.toolbar {
  display: flex;
  align-items: center;
  gap: 16px;
}

.search {
  position: relative;
  flex: 1;
  max-width: 420px;
  color: var(--text-faint);
}

.search .icon {
  position: absolute;
  left: 14px;
  top: 50%;
  transform: translateY(-50%);
}

.search-input {
  width: 100%;
  padding-left: 42px;
}

.toolbar-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 10px;
}

.stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 14px;
}
</style>
