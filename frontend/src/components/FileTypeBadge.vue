<script setup lang="ts">
import { computed } from "vue";
import { badgeLabel, categoryColor } from "../utils/category";

const props = defineProps<{ fileName: string; category: string }>();

const label = computed(() => badgeLabel(props.fileName));
const color = computed(() => categoryColor(props.category));
</script>

<template>
  <span class="file-badge" :style="{ color }" aria-hidden="true">{{ label }}</span>
</template>

<style scoped>
.file-badge {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  background: var(--bg-chip);
  border: 1px solid var(--border-control);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.02em;
  flex: none;
}
</style>
