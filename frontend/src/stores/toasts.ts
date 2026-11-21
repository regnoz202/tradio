import { reactive } from "vue";

export interface Toast {
  id: number;
  message: string;
  tone: "info" | "error";
  actionLabel?: string;
  action?: () => void;
}

export const toastDuration = 5000;

const toasts = reactive<Toast[]>([]);
const timers = new Map<number, ReturnType<typeof setTimeout>>();
let nextId = 1;

function dismiss(id: number): void {
  const index = toasts.findIndex((t) => t.id === id);
  if (index >= 0) {
    toasts.splice(index, 1);
  }
  const timer = timers.get(id);
  if (timer) {
    clearTimeout(timer);
    timers.delete(id);
  }
}

function push(message: string, options: Partial<Omit<Toast, "id" | "message">> = {}): number {
  const id = nextId++;
  toasts.push({ id, message, tone: options.tone ?? "info", actionLabel: options.actionLabel, action: options.action });
  timers.set(id, setTimeout(() => dismiss(id), toastDuration));
  while (toasts.length > 4) {
    dismiss(toasts[0].id);
  }
  return id;
}

function runAction(id: number): void {
  const toast = toasts.find((t) => t.id === id);
  toast?.action?.();
  dismiss(id);
}

function clear(): void {
  [...toasts].forEach((t) => dismiss(t.id));
}

export function useToasts() {
  return { toasts, push, dismiss, runAction, clear };
}
