<script setup lang="ts">
import { computed } from "vue";
import FileTypeBadge from "../components/FileTypeBadge.vue";
import StatusBadge from "../components/StatusBadge.vue";
import StatCard from "../components/StatCard.vue";
import FileMap from "../components/FileMap.vue";
import ConnectionTable from "../components/ConnectionTable.vue";
import AppIcon from "../components/icons/AppIcon.vue";
import { useDownloads } from "../stores/downloads";
import { useI18n } from "../i18n/useI18n";
import { formatBytes, formatDateTime, formatEta, formatPercent, formatSpeedParts, progressRatio, unknownValue } from "../utils/format";
import { errorMessage } from "../utils/errors";
import { baseName } from "../utils/category";
import { navigate } from "../router";
import * as actions from "../actions";

const props = defineProps<{ id: string }>();
const store = useDownloads();
const { t, intlLocale } = useI18n();

const d = computed(() => store.get(props.id));

const running = computed(() => d.value?.status === "downloading" || d.value?.status === "probing");
const speed = computed(() => formatSpeedParts(running.value ? d.value?.speed ?? 0 : 0, intlLocale.value));
const remaining = computed(() => (d.value && d.value.size >= 0 ? Math.max(0, d.value.size - d.value.downloaded) : -1));
const activeCount = computed(() => d.value?.segments.filter((s) => s.state === "active").length ?? 0);
const finishedCount = computed(() => d.value?.segments.filter((s) => s.state === "finished").length ?? 0);
const percent = computed(() => {
  if (!d.value) {
    return unknownValue;
  }
  return d.value.status === "completed" ? formatPercent(1, 1, intlLocale.value) : formatPercent(d.value.downloaded, d.value.size, intlLocale.value);
});

const sizeValue = computed(() => {
  if (!d.value || d.value.size < 0) {
    return t("info.sizeUnknown");
  }
  const size = formatBytes(d.value.size, intlLocale.value);
  return d.value.segments.length > 1 ? t("info.sizeValue", { size, count: d.value.segments.length }) : size;
});

const resumableText = computed(() => {
  if (!d.value) {
    return "";
  }
  if (d.value.status === "queued" && !d.value.protocol) {
    return t("info.resumableUnknown");
  }
  return d.value.resumable ? t("info.resumableYes") : t("info.resumableNo");
});

const failure = computed(() =>
  d.value?.status === "failed" ? errorMessage(d.value.errorCode, { folder: d.value.directory, needed: formatBytes(remaining.value, intlLocale.value) }) : "",
);
</script>

<template>
  <div v-if="d" class="detail">
    <header class="head">
      <button type="button" class="btn-round" :aria-label="t('detail.back')" @click="navigate({ name: 'list' })">
        <AppIcon name="back" :size="17" />
      </button>
      <FileTypeBadge :file-name="d.fileName" :category="d.category" />
      <div class="head-text">
        <h1 class="file-title" :title="d.fileName">{{ d.fileName }}</h1>
        <p class="head-sub">
          <StatusBadge :status="d.status" />
          <span class="to" :title="d.directory">{{ t("detail.to", { folder: baseName(d.directory) }) }}</span>
        </p>
      </div>
      <div class="head-actions">
        <button v-if="actions.canPause(d)" type="button" class="btn btn-secondary" @click="actions.pause(d)">
          <AppIcon name="pause" :size="16" />{{ t("detail.pause") }}
        </button>
        <button v-if="actions.canResume(d)" type="button" class="btn btn-primary" @click="actions.resume(d)">
          <AppIcon name="play" :size="16" />{{ t("detail.resume") }}
        </button>
        <button v-if="actions.canRetry(d)" type="button" class="btn btn-primary" @click="actions.retry(d)">
          <AppIcon name="refresh" :size="16" />{{ t("detail.retry") }}
        </button>
        <button v-if="d.status === 'failed' && actions.canRestart(d)" type="button" class="btn btn-secondary" @click="actions.restart(d)">
          {{ t("detail.restart") }}
        </button>
        <button v-if="d.status === 'completed'" type="button" class="btn btn-primary" @click="actions.openFile(d)">
          <AppIcon name="file" :size="16" />{{ t("detail.openFile") }}
        </button>
        <button type="button" class="btn btn-secondary" @click="actions.reveal(d)">
          <AppIcon name="folder" :size="16" />{{ t("detail.openFolder") }}
        </button>
        <button v-if="d.status !== 'completed'" type="button" class="btn btn-danger" @click="actions.cancelDownload(d)">
          {{ t("detail.cancelDownload") }}
        </button>
        <button v-else type="button" class="btn btn-danger" @click="actions.confirmRemove(d, false)">
          {{ t("detail.remove") }}
        </button>
      </div>
    </header>

    <p v-if="failure" class="failure card">{{ failure }}</p>

    <div class="stats">
      <StatCard icon="percent" :label="t('detail.progress')" :value="percent" :sub="d.size >= 0 ? t('download.subProgress', { done: formatBytes(d.downloaded, intlLocale), total: formatBytes(d.size, intlLocale) }) : t('download.subUnknown', { done: formatBytes(d.downloaded, intlLocale) })">
        <span class="thin-bar"><span class="thin-fill" :style="{ width: `${(d.status === 'completed' ? 1 : progressRatio(d.downloaded, d.size)) * 100}%` }"></span></span>
      </StatCard>
      <StatCard icon="speed" :label="t('detail.speed')" :value="speed.value" :unit="speed.unit" />
      <StatCard
        icon="hourglass"
        :label="t('detail.timeLeft')"
        :value="running ? formatEta(d.etaSeconds, intlLocale) : unknownValue"
        :sub="remaining >= 0 ? t('detail.left', { size: formatBytes(remaining, intlLocale) }) : ''"
      />
      <StatCard
        icon="layers"
        :label="t('detail.connections')"
        :value="t('detail.active', { count: running ? d.activeConnections : activeCount })"
        :sub="t('detail.finished', { count: finishedCount })"
      />
    </div>

    <div class="columns">
      <div class="main-column">
        <FileMap :download="d" />
        <ConnectionTable :segments="d.segments" :status="d.status" />
      </div>
      <aside class="card info">
        <h3 class="section-title">{{ t("info.title") }}</h3>
        <dl>
          <dt>{{ t("info.source") }}</dt>
          <dd class="source">
            <span class="ellipsis" :title="d.url">{{ d.displayUrl || d.url }}</span>
            <button type="button" class="copy" :aria-label="t('info.copy')" :title="t('info.copy')" @click="actions.copyLink(d)">
              <AppIcon name="copy" :size="15" />
            </button>
          </dd>
          <dt>{{ t("info.size") }}</dt>
          <dd>{{ sizeValue }}</dd>
          <dt>{{ t("info.resumable") }}</dt>
          <dd class="resumable" :class="{ yes: d.resumable }">
            <AppIcon v-if="d.resumable" name="check" :size="15" />
            <span>{{ resumableText }}</span>
          </dd>
          <dt>{{ t("info.protocol") }}</dt>
          <dd>{{ d.protocol || unknownValue }}</dd>
          <dt>{{ t("info.category") }}</dt>
          <dd>{{ t(`categories.${d.category.toLowerCase()}`) }}</dd>
          <dt>{{ t("info.folder") }}</dt>
          <dd class="ellipsis" :title="d.directory">{{ d.directory || unknownValue }}</dd>
          <dt>{{ t("info.added") }}</dt>
          <dd>{{ formatDateTime(d.addedAt, intlLocale) }}</dd>
          <template v-if="d.completedAt">
            <dt>{{ t("info.completed") }}</dt>
            <dd>{{ formatDateTime(d.completedAt, intlLocale) }}</dd>
          </template>
        </dl>
      </aside>
    </div>
  </div>
  <div v-else class="missing">
    <p>{{ t("detail.notFound") }}</p>
    <button type="button" class="btn btn-secondary" @click="navigate({ name: 'list' })">{{ t("detail.back") }}</button>
  </div>
</template>

<style scoped>
.detail {
  display: flex;
  flex-direction: column;
  gap: 18px;
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  padding-right: 4px;
}

.head {
  display: flex;
  align-items: center;
  gap: 14px;
}

.head-text {
  min-width: 0;
  flex: 1;
}

.file-title {
  margin: 0;
  font-size: 19px;
  font-weight: 700;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.head-sub {
  margin: 4px 0 0;
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 13px;
  color: var(--text-muted);
  min-width: 0;
}

.to {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.head-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.failure {
  margin: 0;
  padding: 14px 18px;
  color: var(--status-failed-text);
  border-color: var(--border-danger);
}

.stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 14px;
}

.thin-bar {
  display: block;
  height: 4px;
  border-radius: 2px;
  background: var(--track);
  overflow: hidden;
}

.thin-fill {
  display: block;
  height: 100%;
  background: var(--status-downloading);
}

.columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(280px, 26vw, 360px);
  gap: 14px;
  align-items: start;
}

.main-column {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.info {
  padding: 18px 20px;
}

.section-title {
  margin: 0 0 12px;
  font-size: 16px;
  font-weight: 700;
}

dl {
  margin: 0;
  display: flex;
  flex-direction: column;
}

dt {
  font-size: 13px;
  color: var(--text-muted);
  margin-top: 12px;
}

dt:first-child {
  margin-top: 0;
}

dd {
  margin: 2px 0 0;
  color: var(--text-strong);
  min-width: 0;
}

.ellipsis {
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.source {
  display: flex;
  align-items: center;
  gap: 8px;
}

.source .ellipsis {
  flex: 1;
}

.copy {
  border: 0;
  background: var(--bg-chip);
  color: var(--text-secondary);
  width: 28px;
  height: 28px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
}

.resumable {
  display: flex;
  gap: 6px;
  align-items: flex-start;
}

.resumable.yes {
  color: var(--status-completed-text);
}

.missing {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  height: 100%;
  color: var(--text-muted);
}
</style>
