<script setup lang="ts">
import { computed } from 'vue'
import { cn } from '@/lib/utils'

const props = withDefaults(defineProps<{
  variant?: 'default' | 'secondary' | 'destructive' | 'outline' | 'success' | 'warning'
  class?: string
}>(), {
  variant: 'default',
})

const classes = computed(() =>
  cn(
    'inline-flex items-center rounded-md border px-2.5 py-0.5 text-xs font-semibold transition-colors focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2',
    {
      'border-transparent bg-primary text-primary-foreground shadow-sm': props.variant === 'default',
      'border-transparent bg-secondary text-secondary-foreground': props.variant === 'secondary',
      'border-transparent bg-destructive text-destructive-foreground shadow-sm': props.variant === 'destructive',
      'text-foreground': props.variant === 'outline',
      'border-transparent bg-success/15 text-success': props.variant === 'success',
      'border-transparent bg-warning/15 text-warning': props.variant === 'warning',
    },
    props.class,
  )
)
</script>

<template>
  <span :class="classes">
    <slot />
  </span>
</template>
