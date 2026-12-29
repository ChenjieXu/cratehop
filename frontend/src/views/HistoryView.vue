<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Badge from '@/components/ui/Badge.vue'
import { useTaskStore, type HistoryRecord } from '@/stores/task'

const { t } = useI18n()
const taskStore = useTaskStore()

function badgeVariant(status: HistoryRecord['status']): 'success' | 'warning' | 'destructive' {
  if (status === 'success') return 'success'
  if (status === 'partial' || status === 'cancelled') return 'warning'
  return 'destructive'
}
</script>

<template>
  <div class="space-y-2">
    <div
      v-for="item in taskStore.history"
      :key="item.id"
      class="hist-item"
    >
      <div class="flex justify-between items-center">
        <span class="font-mono text-xs"><b v-if="item.host">{{ item.host }} · </b>{{ item.time }}</span>
        <Badge :variant="badgeVariant(item.status)" class="text-[10px]">{{ t('history.' + item.status) }}</Badge>
      </div>
      <div class="text-[11px] text-muted-foreground mt-1">
        {{ item.total }} {{ t('history.images') }} · {{ item.duration }}
        <span v-if="item.completed" class="text-success"> · {{ item.completed }} ✓</span>
        <span v-if="item.failed" class="text-destructive"> · {{ item.failed }} ✗</span>
        <span v-if="item.skipped" class="text-muted-foreground"> · {{ item.skipped }} {{ t('progress.skipped') }}</span>
        <span v-if="item.cancelled"> · {{ item.cancelled }} {{ t('progress.cancelled') }}</span>
      </div>
    </div>
    <div v-if="taskStore.history.length === 0" class="text-center py-5 text-muted-foreground text-xs">
      {{ t('history.noHistory') }}
    </div>
  </div>
</template>

<style scoped>
.hist-item {
  background: var(--color-card);
  border: 1px solid var(--color-border);
  border-radius: 8px;
  padding: 12px 16px;
}
.hist-item:hover {
  border-color: var(--color-muted-foreground);
}
</style>
