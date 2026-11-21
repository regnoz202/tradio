<script setup lang="ts">
import ModalShell from "./ModalShell.vue";
import { closeConfirm, confirmState } from "../controller";

function confirm(): void {
  const action = confirmState.onConfirm;
  closeConfirm();
  action?.();
}
</script>

<template>
  <ModalShell v-if="confirmState.open" labelled-by="confirm-title" :width="440" @close="closeConfirm">
    <div class="confirm">
      <h2 id="confirm-title" class="confirm-title">{{ confirmState.title }}</h2>
      <p class="confirm-body">{{ confirmState.body }}</p>
      <div class="confirm-actions">
        <button type="button" class="btn btn-secondary" data-autofocus @click="closeConfirm">{{ confirmState.cancelLabel }}</button>
        <button type="button" class="btn" :class="confirmState.danger ? 'btn-danger' : 'btn-primary'" @click="confirm">{{ confirmState.confirmLabel }}</button>
      </div>
    </div>
  </ModalShell>
</template>

<style scoped>
.confirm {
  padding: 22px 24px;
}

.confirm-title {
  margin: 0 0 8px;
  font-size: 17px;
  font-weight: 700;
}

.confirm-body {
  margin: 0;
  color: var(--text-secondary);
  overflow-wrap: anywhere;
}

.confirm-actions {
  margin-top: 20px;
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
</style>
