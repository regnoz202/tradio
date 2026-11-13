<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from "vue";

const props = withDefaults(defineProps<{ labelledBy: string; width?: number }>(), { width: 580 });
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLElement | null>(null);
let previousFocus: HTMLElement | null = null;

function focusable(): HTMLElement[] {
  return [...(dialog.value?.querySelectorAll<HTMLElement>("button, input, select, textarea, [tabindex]:not([tabindex='-1'])") ?? [])].filter(
    (el) => !el.hasAttribute("disabled"),
  );
}

function onKey(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
    return;
  }
  if (event.key !== "Tab") {
    return;
  }
  const items = focusable();
  if (items.length === 0) {
    return;
  }
  const first = items[0];
  const last = items[items.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

onMounted(async () => {
  previousFocus = document.activeElement as HTMLElement | null;
  await nextTick();
  const autofocus = dialog.value?.querySelector<HTMLElement>("[data-autofocus]");
  (autofocus ?? focusable()[0])?.focus();
});

onBeforeUnmount(() => previousFocus?.focus());
</script>

<template>
  <div class="backdrop" @mousedown.self="emit('close')">
    <div ref="dialog" class="dialog" role="dialog" aria-modal="true" :aria-labelledby="props.labelledBy" :style="{ maxWidth: `${props.width}px` }" @keydown="onKey">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.backdrop {
  position: fixed;
  inset: 0;
  z-index: 40;
  background: rgba(5, 5, 7, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.dialog {
  width: 100%;
  max-height: calc(100vh - 48px);
  overflow: auto;
  background: var(--bg-card);
  border: 1px solid var(--border-card);
  border-radius: var(--radius-dialog);
  box-shadow: var(--shadow-dialog);
}
</style>
