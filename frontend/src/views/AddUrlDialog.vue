<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import ModalShell from "../components/ModalShell.vue";
import AppIcon from "../components/icons/AppIcon.vue";
import type { Category, ProbeResult } from "../types";
import { categories } from "../types";
import { downloadsApi, errorKeyOf, settingsApi, systemApi } from "../services/api";
import { useSettings } from "../stores/settings";
import { useToasts } from "../stores/toasts";
import { useI18n } from "../i18n/useI18n";
import { parseUrls } from "../utils/url";
import { categoryFor, joinPath } from "../utils/category";
import { formatBytes } from "../utils/format";
import { errorMessage } from "../utils/errors";
import { startDownloads } from "../controller";
import { backend } from "../backend";

const props = defineProps<{ initialText: string }>();
const emit = defineEmits<{ close: [] }>();

const { t, intlLocale } = useI18n();
const settings = useSettings().current;
const toasts = useToasts();

const text = ref(props.initialText);
const probe = ref<ProbeResult | null>(null);
const probing = ref(false);
const fileName = ref("");
const fileNameEdited = ref(false);
const folderOverride = ref("");
const category = ref<Category>("Other");
const categoryEdited = ref(false);
const connections = ref(settings.value?.maxConnections ?? 8);
const openFolder = ref(false);
const submitting = ref(false);
let debounce: ReturnType<typeof setTimeout> | null = null;
let probeSequence = 0;

const urls = computed(() => parseUrls(text.value));
const batch = computed(() => urls.value.length > 1);
const singleUrl = computed(() => (urls.value.length === 1 ? urls.value[0] : ""));
const canSubmit = computed(() => !submitting.value && (batch.value || singleUrl.value !== ""));
const showInvalid = computed(() => text.value.trim() !== "" && urls.value.length === 0);

const root = computed(() => settings.value?.downloadRoot ?? "");
const folder = computed(() => {
  if (folderOverride.value) {
    return folderOverride.value;
  }
  return settings.value?.sortIntoCategoryFolders ? joinPath(root.value, category.value) : root.value;
});

const hint = computed(() => (connections.value <= 4 ? t("add.hintFew") : connections.value <= 16 ? t("add.hintGood") : t("add.hintMany")));

const typeLabel = computed(() => {
  const value = probe.value?.contentType ?? "";
  return value ? value.split(";")[0] : t("add.unknown");
});

function scheduleProbe(): void {
  if (debounce) {
    clearTimeout(debounce);
  }
  probe.value = null;
  if (!singleUrl.value) {
    probing.value = false;
    return;
  }
  probing.value = true;
  const url = singleUrl.value;
  debounce = setTimeout(() => void runProbe(url), 400);
}

async function runProbe(url: string): Promise<void> {
  const sequence = ++probeSequence;
  try {
    const result = await downloadsApi.probe(url);
    if (sequence !== probeSequence) {
      return;
    }
    probe.value = result;
    if (!result.errorCode) {
      applyProbe(result);
    }
  } catch (error) {
    if (sequence === probeSequence) {
      probe.value = { url, finalUrl: "", fileName: "", contentType: "", category: "", size: -1, resumable: false, directory: "", errorCode: errorKeyOf(error) };
    }
  } finally {
    if (sequence === probeSequence) {
      probing.value = false;
    }
  }
}

function applyProbe(result: ProbeResult): void {
  if (!fileNameEdited.value) {
    fileName.value = result.fileName;
  }
  if (!categoryEdited.value) {
    category.value = (categories as string[]).includes(result.category) ? (result.category as Category) : categoryFor(result.fileName);
  }
}

watch(singleUrl, scheduleProbe);

async function chooseFolder(): Promise<void> {
  try {
    const chosen = await settingsApi.chooseFolder();
    if (chosen) {
      folderOverride.value = chosen;
    }
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

function requestDirectory(): string {
  if (folderOverride.value) {
    return folderOverride.value;
  }
  return categoryEdited.value ? folder.value : "";
}

async function submit(startNow: boolean): Promise<void> {
  if (!canSubmit.value) {
    return;
  }
  submitting.value = true;
  try {
    if (batch.value) {
      await startDownloads(backend, urls.value);
    } else {
      await downloadsApi.add({
        url: singleUrl.value, fileName: fileNameEdited.value ? fileName.value.trim() : "", directory: requestDirectory(),
        category: categoryEdited.value ? category.value : "", connections: connections.value,
        openFolderWhenDone: openFolder.value, startNow,
      });
      toasts.push(t(startNow ? "toast.downloadStarted" : "toast.addedToQueue"));
    }
    emit("close");
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  } finally {
    submitting.value = false;
  }
}

onMounted(async () => {
  if (!text.value) {
    try {
      const clip = await systemApi.clipboardText();
      if (parseUrls(clip).length > 0) {
        text.value = parseUrls(clip).join("\n");
      }
    } catch {
      text.value = "";
    }
  }
  scheduleProbe();
});

onBeforeUnmount(() => {
  if (debounce) {
    clearTimeout(debounce);
  }
  probeSequence++;
});
</script>

<template>
  <ModalShell labelled-by="add-title" @close="emit('close')">
    <header class="head">
      <h2 id="add-title" class="title">{{ t("add.title") }}</h2>
      <button type="button" class="btn-round close" :aria-label="t('add.close')" @click="emit('close')">
        <AppIcon name="close" :size="16" />
      </button>
    </header>
    <form class="body" @submit.prevent="submit(true)">
      <label class="field">
        <span class="label">{{ t("add.url") }}</span>
        <textarea
          v-model="text"
          class="input url-input"
          :rows="batch ? Math.min(6, urls.length) : 1"
          :placeholder="t('add.urlPlaceholder')"
          spellcheck="false"
          data-autofocus
          data-testid="url-input"
          @keydown.enter.exact.prevent="submit(true)"
        ></textarea>
      </label>
      <p v-if="showInvalid" class="inline-error" data-testid="invalid-url">{{ t("add.invalidUrl") }}</p>

      <template v-if="batch">
        <div class="batch">
          <p class="batch-title">{{ t("add.batchTitle", { count: urls.length }) }}</p>
          <ul class="batch-list">
            <li v-for="u in urls" :key="u">{{ u }}</li>
          </ul>
          <p class="hint">{{ t("add.batchHint") }}</p>
        </div>
      </template>

      <template v-else>
        <p v-if="probing" class="checking" data-testid="checking">{{ t("add.checking") }}</p>
        <p v-else-if="probe?.errorCode" class="inline-error" data-testid="probe-error">{{ errorMessage(probe.errorCode, { folder }) }}</p>
        <div v-else-if="probe" class="info-strip" data-testid="probe-info">
          <div><span class="label">{{ t("add.size") }}</span><span>{{ probe.size >= 0 ? formatBytes(probe.size, intlLocale) : t("add.unknown") }}</span></div>
          <div><span class="label">{{ t("add.type") }}</span><span class="ellipsis">{{ typeLabel }}</span></div>
          <div><span class="label">{{ t("add.resumable") }}</span><span :class="probe.resumable ? 'yes' : 'no'">{{ probe.resumable ? t("add.yes") : t("add.no") }}</span></div>
        </div>

        <label class="field">
          <span class="label">{{ t("add.saveAs") }}</span>
          <input v-model="fileName" class="input" spellcheck="false" @input="fileNameEdited = true" />
        </label>
        <div class="field">
          <span id="folder-label" class="label">{{ t("add.folder") }}</span>
          <div class="joined">
            <input class="input" :value="folder" readonly aria-labelledby="folder-label" />
            <button type="button" class="btn btn-secondary" @click="chooseFolder">{{ t("add.change") }}</button>
          </div>
        </div>
        <label class="field">
          <span class="label">{{ t("add.category") }}</span>
          <select v-model="category" class="select" @change="categoryEdited = true">
            <option v-for="c in categories" :key="c" :value="c">{{ t(`categories.${c.toLowerCase()}`) }}</option>
          </select>
        </label>
        <div class="field">
          <label class="label slider-label" for="connections">
            <span>{{ t("add.connections") }}</span>
            <span class="slider-value">{{ connections }}</span>
          </label>
          <input id="connections" v-model.number="connections" type="range" min="1" max="32" step="1" class="slider" />
          <div class="scale" aria-hidden="true"><span>1</span><span>8</span><span>16</span><span>24</span><span>32</span></div>
          <p class="hint">{{ hint }}</p>
        </div>
        <label class="check">
          <input v-model="openFolder" type="checkbox" />
          <span>{{ t("add.openFolder") }}</span>
        </label>
      </template>
    </form>
    <footer class="foot">
      <button type="button" class="btn btn-text" @click="emit('close')">{{ t("add.cancel") }}</button>
      <button type="button" class="btn btn-secondary" :disabled="!canSubmit" data-testid="add-queue" @click="submit(false)">{{ t("add.addToQueue") }}</button>
      <button type="button" class="btn btn-primary" :disabled="!canSubmit" data-testid="download-now" @click="submit(true)">
        <AppIcon name="download" :size="16" />
        {{ t("add.downloadNow") }}
      </button>
    </footer>
  </ModalShell>
</template>

<style scoped>
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 6px 24px;
}

.title {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}

.close {
  width: 34px;
  height: 34px;
}

.body {
  padding: 8px 24px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.label {
  font-size: 13px;
  color: var(--text-secondary);
}

.url-input {
  height: auto;
  min-height: 42px;
  padding: 10px 14px;
  resize: none;
  line-height: 20px;
  font-family: inherit;
  overflow-wrap: anywhere;
}

.info-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  padding: 12px 14px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
}

.info-strip > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.ellipsis {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.yes {
  color: var(--status-completed-text);
}

.no {
  color: var(--status-paused-text);
}

.checking {
  margin: 0;
  color: var(--text-muted);
}

.inline-error {
  margin: 0;
  color: var(--status-failed-text);
  font-size: 13px;
}

.joined {
  display: flex;
}

.joined .input {
  flex: 1;
  border-top-right-radius: 0;
  border-bottom-right-radius: 0;
}

.joined .btn {
  border-top-left-radius: 0;
  border-bottom-left-radius: 0;
  margin-left: -1px;
}

.slider-label {
  display: flex;
  justify-content: space-between;
}

.slider-value {
  color: var(--accent-text);
  font-weight: 600;
}

.slider {
  width: 100%;
}

.scale {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--text-faint);
}

.hint {
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
}

.check {
  display: flex;
  align-items: center;
  gap: 10px;
}

.batch-title {
  margin: 0 0 6px;
  font-weight: 600;
}

.batch-list {
  margin: 0 0 8px;
  padding: 10px 14px 10px 30px;
  max-height: 160px;
  overflow: auto;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
  font-size: 13px;
  color: var(--text-secondary);
  overflow-wrap: anywhere;
}

.foot {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 20px;
  background: var(--bg-input);
  border-top: 1px solid var(--border-card);
}
</style>
