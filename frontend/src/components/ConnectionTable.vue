<script setup lang="ts">
import type { Segment, Status } from "../types";
import { useI18n } from "../i18n/useI18n";
import { formatBytes, formatPercent, formatSpeed, progressRatio, unknownValue } from "../utils/format";

defineProps<{ segments: Segment[]; status: Status }>();
const { t, intlLocale } = useI18n();

function stateLabel(segment: Segment): string {
  if (segment.state === "retrying") {
    return t("segment.retrying", { seconds: Math.max(1, Math.ceil(segment.retryInSeconds)) });
  }
  return t(`segment.${segment.state}`);
}
</script>

<template>
  <section class="card conn-card">
    <h3 class="section-title">{{ t("detail.connections") }}</h3>
    <p v-if="segments.length === 0" class="empty">{{ t("detail.noConnections") }}</p>
    <div v-else class="scroll">
      <table class="conn-table">
        <thead>
          <tr>
            <th class="col-no">{{ t("detail.number") }}</th>
            <th>{{ t("detail.range") }}</th>
            <th class="col-progress">{{ t("detail.segmentProgress") }}</th>
            <th class="col-speed">{{ t("detail.speed") }}</th>
            <th class="col-state">{{ t("table.status") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(segment, index) in segments" :key="segment.start">
            <td class="col-no">{{ index + 1 }}</td>
            <td>{{ t("detail.rangeValue", { start: formatBytes(segment.start, intlLocale), end: formatBytes(segment.end, intlLocale) }) }}</td>
            <td class="col-progress">
              <span class="bar"><span class="fill" :data-state="segment.state" :style="{ width: `${progressRatio(segment.current - segment.start, segment.end - segment.start) * 100}%` }"></span></span>
              <span class="pct">{{ formatPercent(segment.current - segment.start, segment.end - segment.start, intlLocale) }}</span>
            </td>
            <td class="col-speed">{{ segment.state === "active" && status === "downloading" ? formatSpeed(segment.speed, intlLocale) : unknownValue }}</td>
            <td class="col-state" :data-state="segment.state">{{ stateLabel(segment) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.conn-card {
  padding: 18px 20px;
  min-width: 0;
}

.section-title {
  margin: 0 0 12px;
  font-size: 16px;
  font-weight: 700;
}

.empty {
  margin: 0;
  color: var(--text-muted);
}

.scroll {
  max-height: 320px;
  overflow: auto;
}

.conn-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

th {
  position: sticky;
  top: 0;
  background: var(--bg-card-header);
  color: var(--text-secondary);
  font-weight: 400;
  text-align: left;
  padding: 9px 10px;
}

td {
  padding: 9px 10px;
  border-top: 1px solid var(--border-row);
  white-space: nowrap;
}

.col-no {
  width: 48px;
}

.col-progress {
  width: 34%;
}

.bar {
  display: inline-block;
  vertical-align: middle;
  width: calc(100% - 52px);
  height: 6px;
  border-radius: 3px;
  background: var(--track);
  overflow: hidden;
}

.fill {
  display: block;
  height: 100%;
  background: var(--status-downloading);
}

.fill[data-state="finished"] {
  background: var(--status-completed);
}

.fill[data-state="retrying"] {
  background: var(--status-paused);
}

.pct {
  display: inline-block;
  width: 44px;
  text-align: right;
  color: var(--text-secondary);
}

.col-speed {
  text-align: right;
  width: 100px;
}

.col-state[data-state="active"] { color: var(--status-downloading-text); }
.col-state[data-state="finished"] { color: var(--status-completed-text); }
.col-state[data-state="retrying"] { color: var(--status-paused-text); }
.col-state[data-state="waiting"] { color: var(--text-muted); }
</style>
