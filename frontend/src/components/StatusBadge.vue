<script setup lang="ts">
import { computed } from "vue";
import type { Status } from "../types";
import { useI18n } from "../i18n/useI18n";

const props = defineProps<{ status: Status }>();
const { t } = useI18n();

const tone = computed(() => (props.status === "probing" ? "downloading" : props.status === "canceled" ? "queued" : props.status));
</script>

<template>
  <span class="badge" :data-tone="tone">
    <span class="dot" aria-hidden="true"></span>
    <span class="label">{{ t(`status.${status}`) }}</span>
  </span>
</template>

<style scoped>
.badge {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  white-space: nowrap;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
}

.badge[data-tone="downloading"] .dot { background: var(--status-downloading); }
.badge[data-tone="downloading"] .label { color: var(--status-downloading-text); }
.badge[data-tone="paused"] .dot { background: var(--status-paused); }
.badge[data-tone="paused"] .label { color: var(--status-paused-text); }
.badge[data-tone="queued"] .dot { background: var(--status-queued); }
.badge[data-tone="queued"] .label { color: var(--status-queued-text); }
.badge[data-tone="completed"] .dot { background: var(--status-completed); }
.badge[data-tone="completed"] .label { color: var(--status-completed-text); }
.badge[data-tone="failed"] .dot { background: var(--status-failed); }
.badge[data-tone="failed"] .label { color: var(--status-failed-text); }
</style>
