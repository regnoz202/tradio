<script setup lang="ts">
import IconTile from "./IconTile.vue";
import AppIcon from "./icons/AppIcon.vue";
import type { Category } from "../types";
import { categories } from "../types";
import type { StatusFilter } from "../stores/downloads";
import { useI18n } from "../i18n/useI18n";
import { categoryColor } from "../utils/category";

defineProps<{
  counts: Record<StatusFilter, number>;
  categoryCounts: Record<Category, number>;
  status: StatusFilter;
  category: Category | null;
  settingsActive: boolean;
}>();

const emit = defineEmits<{
  selectStatus: [status: StatusFilter];
  selectCategory: [category: Category];
  openSettings: [];
  quit: [];
}>();

const { t } = useI18n();

const navItems: { status: StatusFilter; icon: string; label: string }[] = [
  { status: "all", icon: "list", label: "nav.all" },
  { status: "downloading", icon: "download", label: "nav.downloading" },
  { status: "paused", icon: "pause", label: "nav.paused" },
  { status: "queued", icon: "clock", label: "nav.queued" },
  { status: "completed", icon: "check", label: "nav.completed" },
  { status: "failed", icon: "alert", label: "nav.failed" },
];
</script>

<template>
  <aside class="sidebar">
    <div class="brand">
      <IconTile icon="download" />
      <div>
        <p class="brand-name">{{ t("app.name") }}</p>
        <p class="brand-tagline">{{ t("app.tagline") }}</p>
      </div>
    </div>
    <nav class="nav" :aria-label="t('nav.main')">
      <button
        v-for="item in navItems"
        :key="item.status"
        type="button"
        class="nav-item"
        :class="{ active: !settingsActive && category === null && status === item.status }"
        :aria-current="!settingsActive && category === null && status === item.status ? 'page' : undefined"
        @click="emit('selectStatus', item.status)"
      >
        <IconTile :icon="item.icon" :active="!settingsActive && category === null && status === item.status" />
        <span class="nav-label">{{ t(item.label) }}</span>
        <span class="nav-count">{{ counts[item.status] }}</span>
      </button>
      <p class="section-title">{{ t("nav.fileTypes") }}</p>
      <button
        v-for="c in categories"
        :key="c"
        type="button"
        class="nav-item type-item"
        :class="{ active: !settingsActive && category === c }"
        :aria-current="!settingsActive && category === c ? 'page' : undefined"
        @click="emit('selectCategory', c)"
      >
        <span class="type-dot" :style="{ background: categoryColor(c) }" aria-hidden="true"></span>
        <span class="nav-label">{{ t(`categories.${c.toLowerCase()}`) }}</span>
        <span class="nav-count">{{ categoryCounts[c] }}</span>
      </button>
    </nav>
    <div class="footer">
      <button type="button" class="nav-item" :class="{ active: settingsActive }" @click="emit('openSettings')">
        <AppIcon name="settings" :size="17" />
        <span class="nav-label">{{ t("nav.settings") }}</span>
      </button>
      <button type="button" class="nav-item" @click="emit('quit')">
        <AppIcon name="quit" :size="17" />
        <span class="nav-label">{{ t("nav.quit") }}</span>
      </button>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  width: 236px;
  flex: none;
  display: flex;
  flex-direction: column;
  padding: 20px 14px 16px;
  gap: 18px;
  overflow-y: auto;
}

.brand {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 8px;
}

.brand p {
  margin: 0;
}

.brand-name {
  font-weight: 700;
  font-size: 16px;
}

.brand-tagline {
  font-size: 13px;
  color: var(--text-muted);
}

.nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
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
  width: 100%;
}

.nav-item:hover {
  background: rgba(255, 255, 255, 0.03);
  color: var(--text-primary);
}

.nav-item.active {
  background: var(--accent-soft);
  color: var(--accent-text-strong);
  font-weight: 600;
}

.nav-label {
  flex: 1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-count {
  color: var(--text-muted);
  font-size: 13px;
  font-weight: 400;
}

.section-title {
  margin: 16px 8px 6px;
  font-size: 13px;
  color: var(--text-faint);
}

.type-item {
  height: 36px;
}

.type-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  margin: 0 10px;
  flex: none;
}

.footer {
  margin-top: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.footer .nav-item {
  padding-left: 14px;
}
</style>
