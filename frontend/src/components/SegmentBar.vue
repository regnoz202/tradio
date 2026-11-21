<script setup lang="ts">
import { computed } from "vue";
import type { Segment, Status } from "../types";
import { progressRatio } from "../utils/format";

const props = defineProps<{ segments: Segment[]; status: Status; size: number; downloaded: number }>();

const maxBars = 16;

const bars = computed(() => {
  if (props.segments.length === 0 || props.segments.length > maxBars) {
    return [{ key: "total", width: progressRatio(props.status === "completed" ? 1 : props.downloaded, props.status === "completed" ? 1 : props.size) }];
  }
  return props.segments.map((s, index) => ({
    key: `${index}-${s.start}`,
    width: s.end > s.start ? progressRatio(s.current - s.start, s.end - s.start) : 1,
  }));
});

const tone = computed(() => (props.status === "probing" ? "downloading" : props.status));
</script>

<template>
  <div class="segment-bar" :data-tone="tone" role="presentation">
    <span v-for="bar in bars" :key="bar.key" class="track">
      <span class="fill" :style="{ width: `${(bar.width * 100).toFixed(2)}%` }"></span>
    </span>
  </div>
</template>

<style scoped>
.segment-bar {
  display: flex;
  gap: 3px;
  width: 100%;
}

.track {
  flex: 1 1 0;
  height: 8px;
  border-radius: var(--radius-bar);
  background: var(--track);
  overflow: hidden;
  min-width: 4px;
}

.fill {
  display: block;
  height: 100%;
  border-radius: var(--radius-bar);
  background: var(--status-queued);
  transition: width 0.25s linear;
}

.segment-bar[data-tone="downloading"] .fill { background: var(--status-downloading); }
.segment-bar[data-tone="paused"] .fill { background: var(--status-paused); }
.segment-bar[data-tone="completed"] .fill { background: var(--status-completed); }
.segment-bar[data-tone="failed"] .fill { background: var(--status-failed); }
</style>
