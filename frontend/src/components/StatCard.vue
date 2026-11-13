<script setup lang="ts">
import IconTile from "./IconTile.vue";

withDefaults(defineProps<{ icon: string; label: string; value: string; unit?: string; sub?: string; positive?: boolean }>(), {
  unit: "",
  sub: "",
  positive: false,
});
</script>

<template>
  <section class="card stat-card">
    <header class="stat-head">
      <IconTile :icon="icon" />
      <span class="stat-label">{{ label }}</span>
    </header>
    <p class="stat-value">
      <span>{{ value }}</span>
      <span v-if="unit" class="stat-unit">{{ unit }}</span>
    </p>
    <slot />
    <p v-if="sub" class="stat-sub" :class="{ positive }">{{ sub }}</p>
  </section>
</template>

<style scoped>
.stat-card {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.stat-head {
  display: flex;
  align-items: center;
  gap: 10px;
}

.stat-label {
  color: var(--text-muted);
  font-size: 14px;
}

.stat-value {
  margin: 0;
  font-size: 28px;
  font-weight: 600;
  line-height: 1.1;
  display: flex;
  align-items: baseline;
  gap: 6px;
  white-space: nowrap;
}

.stat-unit {
  font-size: 14px;
  font-weight: 400;
  color: var(--text-secondary);
}

.stat-sub {
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-sub.positive {
  color: var(--status-completed-text);
}
</style>
