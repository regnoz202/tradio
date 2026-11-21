<script setup lang="ts">
import AppIcon from "./icons/AppIcon.vue";

withDefaults(defineProps<{ icon: string; active?: boolean }>(), { active: true });
</script>

<template>
  <span class="tile" :class="{ inactive: !active }">
    <AppIcon :name="icon" :size="16" />
  </span>
</template>

<style scoped>
.tile {
  width: 30px;
  height: 30px;
  border-radius: var(--radius-tile);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--accent-tile);
  color: #fff;
  flex: none;
}

.tile.inactive {
  background: transparent;
  border: 1px solid var(--border-control);
  color: var(--text-secondary);
}
</style>
