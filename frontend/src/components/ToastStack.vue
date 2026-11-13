<script setup lang="ts">
import { useToasts } from "../stores/toasts";
import { useI18n } from "../i18n/useI18n";
import AppIcon from "./icons/AppIcon.vue";

const { toasts, dismiss, runAction } = useToasts();
const { t } = useI18n();
</script>

<template>
  <div class="toast-stack" role="status" aria-live="polite">
    <div v-for="toast in toasts" :key="toast.id" class="card toast" :class="{ error: toast.tone === 'error' }">
      <span class="toast-message">{{ toast.message }}</span>
      <button v-if="toast.actionLabel" type="button" class="toast-action" @click="runAction(toast.id)">{{ toast.actionLabel }}</button>
      <button type="button" class="toast-close" :aria-label="t('toast.dismiss')" @click="dismiss(toast.id)">
        <AppIcon name="close" :size="14" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.toast-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: flex-end;
}

.toast {
  display: flex;
  align-items: center;
  gap: 12px;
  max-width: 380px;
  padding: 12px 12px 12px 16px;
  font-size: 14px;
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.4);
}

.toast.error {
  border-color: var(--border-danger);
}

.toast-message {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

.toast-action {
  border: 0;
  background: none;
  color: var(--accent-text);
  font-weight: 600;
  padding: 4px 6px;
  border-radius: 6px;
}

.toast-close {
  border: 0;
  background: none;
  color: var(--text-muted);
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
}
</style>
