<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import type { Download } from "../types";
import { blockSizeBytes, blockStates } from "../utils/filemap";
import type { BlockState } from "../utils/filemap";
import { useI18n } from "../i18n/useI18n";
import { formatBytes } from "../utils/format";

const props = defineProps<{ download: Download }>();
const { t, intlLocale } = useI18n();

const states = ref<BlockState[]>(blockStates(props.download));
let dirty = false;
let timer: ReturnType<typeof setInterval> | null = null;

watch(
  () => props.download,
  () => {
    dirty = true;
  },
);

onMounted(() => {
  timer = setInterval(() => {
    if (dirty) {
      dirty = false;
      states.value = blockStates(props.download);
    }
  }, 250);
});

onBeforeUnmount(() => {
  if (timer) {
    clearInterval(timer);
  }
});

const caption = computed(() => {
  if (!props.download.resumable && props.download.status !== "completed") {
    return t("detail.mapSingle");
  }
  return t("detail.mapCaption", { size: formatBytes(blockSizeBytes(props.download.size), intlLocale.value) });
});
</script>

<template>
  <section class="card map-card">
    <header class="map-head">
      <h3 class="section-title">{{ t("detail.fileMap") }}</h3>
      <ul class="legend">
        <li><span class="swatch downloaded"></span>{{ t("detail.legendDownloaded") }}</li>
        <li><span class="swatch writing"></span>{{ t("detail.legendWriting") }}</li>
        <li><span class="swatch pending"></span>{{ t("detail.legendPending") }}</li>
      </ul>
    </header>
    <div class="map" role="img" :aria-label="t('detail.fileMap')">
      <span v-for="(state, index) in states" :key="index" class="block" :class="state"></span>
    </div>
    <p class="caption">{{ caption }}</p>
  </section>
</template>

<style scoped>
.map-card {
  padding: 18px 20px;
}

.map-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.legend {
  display: flex;
  gap: 16px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 13px;
  color: var(--text-muted);
}

.legend li {
  display: flex;
  align-items: center;
  gap: 6px;
}

.swatch {
  width: 10px;
  height: 10px;
  border-radius: 3px;
}

.map {
  display: grid;
  grid-template-columns: repeat(48, minmax(0, 1fr));
  gap: 3px;
}

.block {
  height: 16px;
  border-radius: 3px;
}

.downloaded {
  background: var(--status-downloading);
}

.writing {
  background: var(--map-writing);
}

.pending {
  background: var(--track);
}

.caption {
  margin: 12px 0 0;
  font-size: 13px;
  color: var(--text-muted);
}
</style>
