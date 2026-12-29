<script setup lang="ts">
import { computed } from 'vue'
import { cn } from '@/lib/utils'

const props = withDefaults(defineProps<{
  value?: number
  max?: number
  class?: string
  indicatorClass?: string
  showValue?: boolean
}>(), {
  value: 0,
  max: 100,
})

const percentage = computed(() => Math.min(Math.max(props.value, 0), props.max))
</script>

<template>
  <div :class="cn('relative h-2 w-full overflow-hidden rounded-full bg-primary/20', $props.class)">
    <div
      :class="cn('h-full rounded-full bg-primary transition-all duration-300 ease-in-out', indicatorClass)"
      :style="{ width: `${(percentage / max) * 100}%` }"
    />
  </div>
</template>
