<script setup lang="ts">
import { cn } from '@/lib/utils'

defineProps<{
  checked?: boolean
  mixed?: boolean
  disabled?: boolean
  class?: string
}>()

const emit = defineEmits<{
  'update:checked': [value: boolean]
}>()
</script>

<template>
  <button
    type="button"
    role="checkbox"
    :aria-checked="mixed ? 'mixed' : checked"
    :disabled="disabled"
    :class="cn(
      'peer h-4 w-4 shrink-0 rounded-sm border border-primary shadow-sm',
      'focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring',
      'disabled:cursor-not-allowed disabled:opacity-50',
      checked || mixed ? 'bg-primary text-primary-foreground' : 'bg-background',
      $props.class,
    )"
    @click.stop="emit('update:checked', !checked)"
  >
    <svg
      v-if="checked || mixed"
      class="h-3.5 w-3.5 mx-auto"
      fill="none"
      viewBox="0 0 24 24"
      stroke="currentColor"
      stroke-width="3"
    >
      <path stroke-linecap="round" stroke-linejoin="round" :d="mixed ? 'M5 12h14' : 'M5 13l4 4L19 7'" />
    </svg>
  </button>
</template>
