<script setup lang="ts">
import { cn } from '@/lib/utils'
import { useToast } from './toast'

const { toasts, dismiss } = useToast()

const variantClasses: Record<string, string> = {
  default: 'border-border bg-background text-foreground',
  success: 'border-green-500/50 bg-card text-green-600 dark:text-green-400',
  destructive: 'border-destructive/50 bg-card text-destructive',
  warning: 'border-yellow-500/50 bg-yellow-500/10 text-yellow-600 dark:text-yellow-400',
}
</script>

<template>
  <Teleport to="body">
    <div class="fixed right-4 top-4 z-[100] flex flex-col gap-2">
      <TransitionGroup name="toast">
        <div
          v-for="t in toasts"
          :key="t.id"
          :class="cn(
            'pointer-events-auto w-80 bg-card break-words rounded-md border p-4 shadow-lg',
            variantClasses[t.variant || 'default']
          )"
        >
          <div class="flex items-start justify-between gap-2">
            <div>
              <p v-if="t.title" class="text-sm font-semibold">{{ t.title }}</p>
              <p v-if="t.description" class="mt-1 text-sm opacity-90">{{ t.description }}</p>
            </div>
            <button
              class="shrink-0 opacity-50 hover:opacity-100"
              @click="dismiss(t.id)"
            >
              <svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>
            </button>
          </div>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.toast-enter-active {
  transition: all 0.2s ease-out;
}
.toast-leave-active {
  transition: all 0.15s ease-in;
}
.toast-enter-from {
  opacity: 0;
  transform: translateX(100%);
}
.toast-leave-to {
  opacity: 0;
  transform: translateX(100%);
}
</style>
