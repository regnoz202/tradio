<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from "vue";
import AppSidebar from "./components/AppSidebar.vue";
import ToastStack from "./components/ToastStack.vue";
import ClipboardPrompt from "./components/ClipboardPrompt.vue";
import ConfirmDialog from "./components/ConfirmDialog.vue";
import DownloadsView from "./views/DownloadsView.vue";
import DetailView from "./views/DetailView.vue";
import SettingsView from "./views/SettingsView.vue";
import AddUrlDialog from "./views/AddUrlDialog.vue";
import type { Category } from "./types";
import type { StatusFilter } from "./stores/downloads";
import { useDownloads } from "./stores/downloads";
import { useSettings } from "./stores/settings";
import { usePrompts } from "./stores/prompts";
import { useToasts } from "./stores/toasts";
import { navigate, route, startRouter } from "./router";
import { addDialog, closeAddDialog, confirmState, focusDownload, handlePaste, initialize, isEditableTarget, openAddDialog, startDownloads } from "./controller";
import { backend } from "./backend";
import { subscribe } from "./services/events";
import { errorKeyOf, systemApi } from "./services/api";
import { translate } from "./i18n/useI18n";
import { errorMessage } from "./utils/errors";

const downloads = useDownloads();
const settings = useSettings();
const prompts = usePrompts();
const toasts = useToasts();

const density = computed(() => settings.current.value?.rowDensity ?? "comfortable");

let unsubscribe: (() => void) | null = null;
let stopRouter: (() => void) | null = null;

function selectStatus(status: StatusFilter): void {
  downloads.filter.status = status;
  downloads.filter.category = null;
  navigate({ name: "list" });
}

function selectCategory(category: Category): void {
  downloads.filter.status = "all";
  downloads.filter.category = category;
  navigate({ name: "list" });
}

function onPaste(event: ClipboardEvent): void {
  if (addDialog.open || confirmState.open || isEditableTarget(event.target)) {
    return;
  }
  const text = event.clipboardData?.getData("text") ?? "";
  if (text) {
    event.preventDefault();
    void handlePaste(backend, text).catch((error) => toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" }));
  }
}

function onKey(event: KeyboardEvent): void {
  const mod = event.ctrlKey || event.metaKey;
  if (mod && event.key.toLowerCase() === "n" && !addDialog.open) {
    event.preventDefault();
    openAddDialog();
  }
}

async function downloadPrompt(): Promise<void> {
  const current = prompts.prompt.value;
  prompts.hide();
  if (current) {
    await startDownloads(backend, [current.url]);
  }
}

function dismissPrompt(): void {
  const current = prompts.prompt.value;
  prompts.hide();
  if (current) {
    void systemApi.dismissClipboardUrl(current.url);
  }
}

function subscribeEvents(): void {
  unsubscribe = subscribe({
    progress: downloads.applyProgress,
    added: downloads.upsert,
    status: downloads.upsert,
    completed: (d) => {
      downloads.upsert(d);
      toasts.push(translate("toast.completed", { name: d.fileName }));
    },
    failed: (d) => {
      downloads.upsert(d);
      toasts.push(`${translate("toast.failed", { name: d.fileName })}. ${errorMessage(d.errorCode, { folder: d.directory })}`, { tone: "error" });
    },
    removed: downloads.remove,
    focus: focusDownload,
    clipboardUrl: prompts.show,
    settingsChanged: settings.apply,
    openAddUrl: () => openAddDialog(),
  });
}

onMounted(async () => {
  stopRouter = startRouter();
  subscribeEvents();
  document.addEventListener("paste", onPaste);
  window.addEventListener("keydown", onKey);
  try {
    await initialize(backend);
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
});

onBeforeUnmount(() => {
  unsubscribe?.();
  stopRouter?.();
  document.removeEventListener("paste", onPaste);
  window.removeEventListener("keydown", onKey);
});
</script>

<template>
  <div class="shell" :data-density="density">
    <AppSidebar
      :counts="downloads.counts.value"
      :category-counts="downloads.categoryCounts.value"
      :status="downloads.filter.status"
      :category="downloads.filter.category"
      :settings-active="route.name === 'settings'"
      @select-status="selectStatus"
      @select-category="selectCategory"
      @open-settings="navigate({ name: 'settings' })"
      @quit="systemApi.quit()"
    />
    <main class="content">
      <DetailView v-if="route.name === 'detail'" :id="route.id" />
      <SettingsView v-else-if="route.name === 'settings'" />
      <DownloadsView v-else />
    </main>
    <div class="overlay-stack">
      <ClipboardPrompt v-if="prompts.prompt.value" :prompt="prompts.prompt.value" @download="downloadPrompt" @dismiss="dismissPrompt" />
      <ToastStack />
    </div>
    <AddUrlDialog v-if="addDialog.open" :initial-text="addDialog.text" @close="closeAddDialog" />
    <ConfirmDialog />
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  height: 100vh;
  background: var(--glow), var(--bg-app);
  --row-padding: 14px;
}

.shell[data-density="compact"] {
  --row-padding: 8px;
}

.content {
  flex: 1;
  min-width: 0;
  padding: 20px 24px 20px 8px;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.content > * {
  flex: 1;
  min-height: 0;
}

.overlay-stack {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 30;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 10px;
  pointer-events: none;
}

.overlay-stack > * {
  pointer-events: auto;
}
</style>
