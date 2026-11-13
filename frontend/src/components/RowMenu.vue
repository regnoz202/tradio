<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import type { Download, MenuAction } from "../types";
import { useI18n } from "../i18n/useI18n";
import { canPause, canRestart, canResume, canRetry } from "../actions";

const props = defineProps<{ download: Download; x: number; y: number }>();
const emit = defineEmits<{ action: [action: MenuAction]; close: [] }>();
const { t } = useI18n();
const menu = ref<HTMLElement | null>(null);

const items = computed(() => {
  const d = props.download;
  const list: { action: MenuAction; label: string; danger?: boolean }[] = [];
  if (d.status === "completed") {
    list.push({ action: "open", label: t("menu.open") });
  }
  list.push({ action: "reveal", label: t("menu.showInFolder") });
  list.push({ action: "copy", label: t("menu.copyLink") });
  if (d.status === "queued") {
    list.push({ action: "startNow", label: t("menu.startNow") });
  }
  if (canPause(d)) {
    list.push({ action: "pause", label: t("menu.pause") });
  }
  if (canResume(d)) {
    list.push({ action: "resume", label: t("menu.resume") });
  }
  if (canRetry(d)) {
    list.push({ action: "retry", label: t("menu.retry") });
  }
  if (canRestart(d) && (d.status === "failed" || !d.resumable)) {
    list.push({ action: "restart", label: t("menu.restart") });
  }
  list.push({ action: "remove", label: t("menu.remove") });
  list.push({ action: "removeDelete", label: t("menu.removeAndDelete"), danger: true });
  return list;
});

const style = computed(() => {
  const width = 240;
  const height = items.value.length * 36 + 12;
  const left = Math.min(props.x, window.innerWidth - width - 8);
  const top = Math.min(props.y, window.innerHeight - height - 8);
  return { left: `${Math.max(8, left)}px`, top: `${Math.max(8, top)}px` };
});

function choose(action: MenuAction): void {
  emit("action", action);
  emit("close");
}

function onKey(event: KeyboardEvent): void {
  const buttons = [...(menu.value?.querySelectorAll<HTMLButtonElement>("button") ?? [])];
  const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
  } else if (event.key === "ArrowDown") {
    event.preventDefault();
    buttons[(index + 1) % buttons.length]?.focus();
  } else if (event.key === "ArrowUp") {
    event.preventDefault();
    buttons[(index - 1 + buttons.length) % buttons.length]?.focus();
  }
}

function onPointer(event: MouseEvent): void {
  if (menu.value && !menu.value.contains(event.target as Node)) {
    emit("close");
  }
}

onMounted(async () => {
  document.addEventListener("mousedown", onPointer);
  await nextTick();
  menu.value?.querySelector<HTMLButtonElement>("button")?.focus();
});

onBeforeUnmount(() => document.removeEventListener("mousedown", onPointer));
</script>

<template>
  <div ref="menu" class="menu card" role="menu" :style="style" @keydown="onKey">
    <button
      v-for="item in items"
      :key="item.action"
      type="button"
      role="menuitem"
      class="menu-item"
      :class="{ danger: item.danger }"
      @click="choose(item.action)"
    >
      {{ item.label }}
    </button>
  </div>
</template>

<style scoped>
.menu {
  position: fixed;
  z-index: 50;
  width: 240px;
  padding: 6px;
  display: flex;
  flex-direction: column;
  box-shadow: var(--shadow-dialog);
}

.menu-item {
  height: 36px;
  padding: 0 12px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-strong);
  text-align: left;
}

.menu-item:hover,
.menu-item:focus-visible {
  background: var(--accent-soft);
  color: var(--text-primary);
  box-shadow: none;
}

.menu-item.danger {
  color: var(--status-failed-text);
}
</style>
