<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import type { Settings } from "../types";
import AppIcon from "../components/icons/AppIcon.vue";
import IconTile from "../components/IconTile.vue";
import { useSettings } from "../stores/settings";
import { useToasts } from "../stores/toasts";
import { useI18n } from "../i18n/useI18n";
import { errorKeyOf, settingsApi, systemApi } from "../services/api";
import { errorMessage } from "../utils/errors";
import { changeDownloadRoot } from "../relocation";
import type { RootChange } from "../relocation";

const store = useSettings();
const toasts = useToasts();
const { t } = useI18n();

const token = ref("");
const connected = ref(false);
const version = ref("");
const activeSection = ref("general");
let poll: ReturnType<typeof setInterval> | null = null;

const sections = [
  { id: "general", icon: "sliders" },
  { id: "connections", icon: "layers" },
  { id: "capture", icon: "plug" },
  { id: "appearance", icon: "palette" },
];

async function update(patch: Partial<Settings>): Promise<void> {
  try {
    await store.update({ get: settingsApi.get, save: settingsApi.save }, patch);
    toasts.push(t("toast.saved"));
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

function numberPatch(key: keyof Settings, event: Event, min: number, max: number, integer = true): void {
  const raw = Number((event.target as HTMLInputElement).value);
  const current = store.current.value;
  if (!current || Number.isNaN(raw)) {
    return;
  }
  const value = Math.min(max, Math.max(min, integer ? Math.round(raw) : raw));
  (event.target as HTMLInputElement).value = String(value);
  if (current[key] !== value) {
    void update({ [key]: value } as Partial<Settings>);
  }
}

function toggle(key: keyof Settings, event: Event): void {
  void update({ [key]: (event.target as HTMLInputElement).checked } as Partial<Settings>);
}

const rootChange: RootChange = {
  saveRoot: (root) => update({ downloadRoot: root }),
  move: settingsApi.moveDownloads,
};

async function switchRoot(next: string): Promise<void> {
  const previous = store.current.value?.downloadRoot ?? "";
  await changeDownloadRoot(previous, next, rootChange);
}

async function chooseFolder(): Promise<void> {
  try {
    const folder = await settingsApi.chooseFolder();
    if (folder) {
      await switchRoot(folder);
    }
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

async function resetFolder(): Promise<void> {
  try {
    await switchRoot(await settingsApi.defaultDownloadRoot());
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

async function copyToken(): Promise<void> {
  try {
    await navigator.clipboard.writeText(token.value);
    toasts.push(t("toast.tokenCopied"));
  } catch {
    toasts.push(t("errors.unknown"), { tone: "error" });
  }
}

async function resetToken(): Promise<void> {
  try {
    token.value = await settingsApi.resetPairing();
    connected.value = false;
    toasts.push(t("settings.tokenReset"));
  } catch (error) {
    toasts.push(errorMessage(errorKeyOf(error)), { tone: "error" });
  }
}

function scrollTo(id: string): void {
  activeSection.value = id;
  document.getElementById(`settings-${id}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
}

async function refreshConnection(): Promise<void> {
  try {
    connected.value = await settingsApi.extensionConnected();
  } catch {
    connected.value = false;
  }
}

onMounted(async () => {
  try {
    [token.value, version.value] = await Promise.all([settingsApi.pairingToken(), systemApi.appVersion()]);
  } catch {
    token.value = "";
  }
  await refreshConnection();
  poll = setInterval(() => void refreshConnection(), 5000);
});

onBeforeUnmount(() => {
  if (poll) {
    clearInterval(poll);
  }
});
</script>

<template>
  <div v-if="store.current.value" class="settings">
    <nav class="section-nav" :aria-label="t('settings.sections')">
      <h1 class="page-title">{{ t("settings.title") }}</h1>
      <button
        v-for="section in sections"
        :key="section.id"
        type="button"
        class="nav-item"
        :class="{ active: activeSection === section.id }"
        @click="scrollTo(section.id)"
      >
        <IconTile :icon="section.icon" :active="activeSection === section.id" />
        <span>{{ t(`settings.${section.id}`) }}</span>
      </button>
      <p v-if="version" class="version">{{ t("app.version", { version }) }}</p>
    </nav>

    <div class="cards">
      <section id="settings-general" class="card section">
        <h2 class="section-title">{{ t("settings.general") }}</h2>
        <div class="field">
          <span id="folder-label" class="label">{{ t("settings.downloadFolder") }}</span>
          <div class="folder-row">
            <div class="joined">
              <input class="input" :value="store.current.value.downloadRoot" readonly aria-labelledby="folder-label" />
              <button type="button" class="btn btn-secondary" @click="chooseFolder">{{ t("settings.change") }}</button>
            </div>
            <button type="button" class="btn btn-text" @click="resetFolder">{{ t("settings.resetDefault") }}</button>
          </div>
        </div>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.sortIntoCategoryFolders" @change="toggle('sortIntoCategoryFolders', $event)" />
          <span><span class="toggle-title">{{ t("settings.sortIntoCategoryFolders") }}</span><span class="hint">{{ t("settings.sortHint") }}</span></span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.closeToTray" @change="toggle('closeToTray', $event)" />
          <span><span class="toggle-title">{{ t("settings.closeToTray") }}</span><span class="hint">{{ t("settings.closeToTrayHint") }}</span></span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.launchAtLogin" @change="toggle('launchAtLogin', $event)" />
          <span class="toggle-title">{{ t("settings.launchAtLogin") }}</span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.notifyOnComplete" @change="toggle('notifyOnComplete', $event)" />
          <span class="toggle-title">{{ t("settings.notifyOnComplete") }}</span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.resumeOnStart" @change="toggle('resumeOnStart', $event)" />
          <span class="toggle-title">{{ t("settings.resumeOnStart") }}</span>
        </label>
      </section>

      <section id="settings-connections" class="card section">
        <h2 class="section-title">{{ t("settings.connections") }}</h2>
        <label class="number-row">
          <span class="toggle-title">{{ t("settings.maxConnections") }}</span>
          <input class="input number" type="number" min="1" max="32" :value="store.current.value.maxConnections" @change="numberPatch('maxConnections', $event, 1, 32)" />
        </label>
        <label class="number-row">
          <span class="toggle-title">{{ t("settings.maxConcurrent") }}</span>
          <input class="input number" type="number" min="1" max="10" :value="store.current.value.maxConcurrentDownloads" @change="numberPatch('maxConcurrentDownloads', $event, 1, 10)" />
        </label>
        <div class="number-row">
          <label class="toggle inline">
            <input type="checkbox" :checked="store.current.value.speedLimitEnabled" @change="toggle('speedLimitEnabled', $event)" />
            <span class="toggle-title">{{ t("settings.speedLimit") }}</span>
          </label>
          <span class="with-unit">
            <input
              class="input number"
              type="number"
              min="0.1"
              max="1000"
              step="0.1"
              :aria-label="t('settings.speedLimitValue')"
              :disabled="!store.current.value.speedLimitEnabled"
              :value="store.current.value.speedLimitMBps"
              @change="numberPatch('speedLimitMBps', $event, 0.1, 1000, false)"
            />
            <span class="unit">{{ t("settings.mbps") }}</span>
          </span>
        </div>
        <label class="number-row">
          <span class="toggle-title">{{ t("settings.retryCount") }}</span>
          <span class="with-unit">
            <input class="input number" type="number" min="0" max="20" :value="store.current.value.retryCount" @change="numberPatch('retryCount', $event, 0, 20)" />
            <span class="unit">{{ t("settings.times") }}</span>
          </span>
        </label>
        <label class="number-row">
          <span class="toggle-title">{{ t("settings.timeout") }}</span>
          <span class="with-unit">
            <input class="input number" type="number" min="5" max="300" :value="store.current.value.readTimeoutSeconds" @change="numberPatch('readTimeoutSeconds', $event, 5, 300)" />
            <span class="unit">{{ t("settings.seconds") }}</span>
          </span>
        </label>
      </section>

      <section id="settings-capture" class="card section">
        <h2 class="section-title">{{ t("settings.capture") }}</h2>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.pasteStartsDownload" @change="toggle('pasteStartsDownload', $event)" />
          <span><span class="toggle-title">{{ t("settings.paste") }}</span><span class="hint">{{ t("settings.pasteHint") }}</span></span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.clipboardDetection" @change="toggle('clipboardDetection', $event)" />
          <span class="toggle-title">{{ t("settings.clipboard") }}</span>
        </label>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.extensionEnabled" @change="toggle('extensionEnabled', $event)" />
          <span>
            <span class="toggle-title">{{ t("settings.extension") }}</span>
            <span class="status-line">
              <span class="dot" :class="{ on: connected && store.current.value.extensionEnabled }"></span>
              {{ !store.current.value.extensionEnabled ? t("settings.off") : connected ? t("settings.connected") : t("settings.notPaired") }}
              <template v-if="store.current.value.extensionEnabled && store.current.value.extensionPort"> · {{ t("settings.port", { port: store.current.value.extensionPort }) }}</template>
            </span>
          </span>
        </label>
        <div v-if="store.current.value.extensionEnabled" class="field token">
          <span id="token-label" class="label">{{ t("settings.token") }}</span>
          <div class="folder-row">
            <input class="input mono" :value="token" readonly aria-labelledby="token-label" />
            <button type="button" class="btn btn-secondary" @click="copyToken"><AppIcon name="copy" :size="15" />{{ t("settings.copy") }}</button>
            <button type="button" class="btn btn-text" @click="resetToken">{{ t("settings.reset") }}</button>
          </div>
          <p class="hint">{{ t("settings.installHint") }}</p>
        </div>
        <label class="toggle">
          <input type="checkbox" :checked="store.current.value.focusOnCapture" @change="toggle('focusOnCapture', $event)" />
          <span class="toggle-title">{{ t("settings.focusOnCapture") }}</span>
        </label>
      </section>

      <section id="settings-appearance" class="card section">
        <h2 class="section-title">{{ t("settings.appearance") }}</h2>
        <label class="number-row">
          <span class="toggle-title">{{ t("settings.language") }}</span>
          <select class="select" :value="store.current.value.language" @change="update({ language: ($event.target as HTMLSelectElement).value as Settings['language'] })">
            <option value="en">{{ t("settings.english") }}</option>
            <option value="id">{{ t("settings.indonesian") }}</option>
          </select>
        </label>
        <fieldset class="radio-group">
          <legend class="toggle-title">{{ t("settings.theme") }}</legend>
          <label class="radio"><input type="radio" name="theme" checked />{{ t("settings.dark") }}</label>
          <label class="radio disabled"><input type="radio" name="theme" disabled />{{ t("settings.light") }} <span class="soon">{{ t("settings.comingSoon") }}</span></label>
        </fieldset>
        <fieldset class="radio-group">
          <legend class="toggle-title">{{ t("settings.density") }}</legend>
          <label class="radio">
            <input type="radio" name="density" :checked="store.current.value.rowDensity === 'comfortable'" @change="update({ rowDensity: 'comfortable' })" />
            {{ t("settings.comfortable") }}
          </label>
          <label class="radio">
            <input type="radio" name="density" :checked="store.current.value.rowDensity === 'compact'" @change="update({ rowDensity: 'compact' })" />
            {{ t("settings.compact") }}
          </label>
        </fieldset>
      </section>
    </div>
  </div>
</template>

<style scoped>
.settings {
  display: flex;
  gap: 24px;
  height: 100%;
  min-height: 0;
}

.section-nav {
  width: 220px;
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.page-title {
  margin: 4px 8px 14px;
  font-size: 19px;
  font-weight: 700;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 42px;
  padding: 0 8px;
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--text-secondary);
  text-align: left;
}

.nav-item:hover {
  color: var(--text-primary);
}

.nav-item.active {
  background: var(--accent-soft);
  color: var(--accent-text-strong);
  font-weight: 600;
}

.version {
  margin: auto 8px 0;
  font-size: 13px;
  color: var(--text-faint);
}

.cards {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-right: 4px;
}

.section {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-width: 760px;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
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

.folder-row {
  display: flex;
  gap: 8px;
  align-items: center;
}

.joined {
  display: flex;
  flex: 1;
  min-width: 0;
}

.joined .input {
  flex: 1;
  min-width: 0;
  border-top-right-radius: 0;
  border-bottom-right-radius: 0;
}

.joined .btn {
  border-top-left-radius: 0;
  border-bottom-left-radius: 0;
  margin-left: -1px;
}

.toggle {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}

.toggle.inline {
  align-items: center;
}

.toggle input {
  margin-top: 2px;
}

.toggle-title {
  display: block;
  color: var(--text-strong);
}

.hint {
  display: block;
  font-size: 13px;
  color: var(--text-muted);
  margin: 2px 0 0;
}

.number-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
}

.number {
  width: 110px;
  text-align: right;
}

.with-unit {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.unit {
  width: 56px;
  font-size: 13px;
  color: var(--text-muted);
}

.status-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--text-muted);
  margin-top: 2px;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--status-queued);
}

.dot.on {
  background: var(--status-completed);
}

.token .input {
  flex: 1;
  min-width: 0;
}

.mono {
  font-family: ui-monospace, "Cascadia Mono", Consolas, monospace;
  font-size: 13px;
}

.radio-group {
  border: 0;
  margin: 0;
  padding: 0;
  display: flex;
  gap: 20px;
  align-items: center;
  flex-wrap: wrap;
}

.radio-group legend {
  float: left;
  min-width: 160px;
}

.radio {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.radio.disabled {
  color: var(--text-faint);
}

.soon {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--bg-chip);
  color: var(--text-muted);
}
</style>
