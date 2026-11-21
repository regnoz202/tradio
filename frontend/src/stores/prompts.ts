import { ref } from "vue";
import type { ClipboardPrompt } from "../types";

export const promptDuration = 15000;

const prompt = ref<ClipboardPrompt | null>(null);
let timer: ReturnType<typeof setTimeout> | null = null;

function clearTimer(): void {
  if (timer) {
    clearTimeout(timer);
    timer = null;
  }
}

function show(next: ClipboardPrompt): void {
  clearTimer();
  prompt.value = next;
  timer = setTimeout(hide, promptDuration);
}

function hide(): void {
  clearTimer();
  prompt.value = null;
}

export function usePrompts() {
  return { prompt, show, hide };
}
