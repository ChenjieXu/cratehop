<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Activity, Gauge, Server } from 'lucide-vue-next'
import { useTaskStore } from '@/stores/task'
import { formatSpeed } from '@/utils/format'
import ListToolbar from './ListToolbar.vue'
import TransferRow from './TransferRow.vue'

const { t } = useI18n()
const store = useTaskStore()
const batch = computed(() => store.taskStatus)
const query = ref('')
const filter = ref('all')
const page = ref(1)
const pageSize = 50
const filtered = computed(() => {
  const text = query.value.trim().toLowerCase()
  const tasks = batch.value?.tasks ?? []
  if (!text && filter.value === 'all') return tasks
  return tasks.filter(task => {
    if (text && !(task.imageName + ':' + task.imageTag).toLowerCase().includes(text)) return false
    if (filter.value === 'active') return ['pulling','saving','transferring','loading'].includes(task.status)
    if (filter.value === 'unfinished') return task.status === 'failed' || task.status === 'cancelled'
    return filter.value === 'all' || task.status === filter.value
  })
})
const rows = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
function reset() {
  page.value = 1
  query.value = ''
  filter.value = 'all'
}
watch(() => batch.value?.id, reset)
</script>

<template>
  <template v-if="batch">
    <div class="summary">
      <div class="line">
        <span v-if="store.target" class="destination"><Server/><strong>{{ store.target }}</strong></span>
        <span>{{ t('progress.processed') }} <b>{{ store.settled }} / {{ batch.totalImages }}</b></span>
        <span v-if="batch.isRunning && store.totalSpeed>0" class="speed"><Gauge/>{{ formatSpeed(store.totalSpeed) }}</span>
      </div>
      <progress v-if="store.stream" :value="store.settled" :max="batch.totalImages" :aria-label="t('progress.processed')"/>
      <progress v-else :value="batch.overallProgress" max="100" :aria-label="t('progress.title')"/>
      <div class="counts">
        <span class="yes">{{ t('progress.completed') }} <b>{{ batch.completedImages }}</b></span>
        <span>{{ t('progress.skipped') }} <b>{{ batch.skippedImages }}</b></span>
        <span :class="{failure:batch.failedImages}">{{ t('progress.failed') }} <b>{{ batch.failedImages }}</b></span>
        <span>{{ t('progress.cancelled') }} <b>{{ batch.cancelledImages || 0 }}</b></span>
      </div>
    </div>
    <ListToolbar v-model:query="query" v-model:filter="filter" v-model:page="page" :count="filtered.length"
      :page-size="pageSize" :filters="['all','active','pending','unfinished','completed','skipped']"/>
    <div v-if="rows.length" class="jobs">
      <TransferRow v-for="task in rows" :key="task.id" :task="task" :stream="store.stream"/>
    </div>
    <div v-else class="empty">
      <p>{{ t('filters.none') }}</p>
      <button class="action mx-auto" @click="reset">{{ t('filters.reset') }}</button>
    </div>
  </template>
  <div v-else class="empty"><Activity class="mx-auto text-primary"/><p>{{ t('progress.noTask') }}</p></div>
</template>

<style scoped>
.summary,.jobs {border:1px solid var(--color-border);border-radius:11px;background:var(--color-background);box-shadow:var(--shadow)}
.summary {padding:16px 18px;font-variant-numeric:tabular-nums}
.line,.line span,.counts {display:flex;align-items:center;gap:16px}
.line span {gap:7px;white-space:nowrap}
.destination {max-width:45%;color:var(--color-primary)}
.destination strong {overflow:hidden;text-overflow:ellipsis}
.line b {font-size:16px}
progress {display:block;width:100%;height:5px;margin-top:12px;border:none;border-radius:5px;overflow:hidden;appearance:none;background:var(--color-border);accent-color:var(--color-primary)}
progress::-webkit-progress-bar {background:var(--color-border)}
progress::-webkit-progress-value {background:var(--color-primary)}
.speed {margin-left:auto;color:var(--color-primary);font-weight:600}
.counts {color:var(--color-muted-foreground);margin-top:10px;flex-wrap:wrap;font-size:12px}
.counts b {margin-left:4px}
.failure {color:var(--color-destructive)}
</style>
