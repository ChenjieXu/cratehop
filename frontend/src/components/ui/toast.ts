import { ref } from 'vue'

export interface Toast {
  id: number
  title?: string
  description?: string
  variant?: 'default' | 'success' | 'destructive' | 'warning'
}

const toasts = ref<Toast[]>([])
let nextId = 0

function toast(options: Omit<Toast, 'id'>) {
  const id = nextId++
  toasts.value.push({ id, ...options })
  setTimeout(() => {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }, 3000)
}

function dismiss(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id)
}

export function useToast() {
  return { toast, toasts, dismiss }
}
