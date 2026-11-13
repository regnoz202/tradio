<script setup lang="ts">
import type { ClipboardPrompt } from "../types";
import FileTypeBadge from "./FileTypeBadge.vue";
import { useI18n } from "../i18n/useI18n";
import { categoryFor } from "../utils/category";

defineProps<{ prompt: ClipboardPrompt }>();
const emit = defineEmits<{ download: []; dismiss: [] }>();
const { t } = useI18n();
</script>

<template>
  <div class="card prompt" role="dialog" :aria-label="t('clipboard.question', { name: prompt.fileName })">
    <FileTypeBadge :file-name="prompt.fileName" :category="categoryFor(prompt.fileName)" />
    <div class="prompt-text">
      <p class="prompt-question">{{ t("clipboard.question", { name: prompt.fileName }) }}</p>
      <p class="prompt-host">{{ prompt.host }}</p>
      <div class="prompt-actions">
        <button type="button" class="btn btn-primary btn-small" @click="emit('download')">{{ t("clipboard.download") }}</button>
        <button type="button" class="btn btn-text btn-small" @click="emit('dismiss')">{{ t("clipboard.dismiss") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.prompt {
  display: flex;
  gap: 12px;
  width: 380px;
  max-width: 100%;
  padding: 14px 16px;
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.4);
}

.prompt-text {
  min-width: 0;
  flex: 1;
}

.prompt-text p {
  margin: 0;
}

.prompt-question {
  font-weight: 600;
  overflow-wrap: anywhere;
}

.prompt-host {
  font-size: 13px;
  color: var(--text-muted);
}

.prompt-actions {
  margin-top: 10px;
  display: flex;
  gap: 6px;
}
</style>
