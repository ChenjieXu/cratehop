<template>
  <Dialog :open="visible" :title="t('work.logs')" @update:open="$emit('update:visible', $event)">
    <div class="flex gap-2 mb-3">
      <Button variant="ghost" size="sm" @click="handleRefresh">
        <RefreshCw class="w-4 h-4 mr-1" />
        {{ t('work.refresh') }}
      </Button>
      <Button variant="ghost" size="sm" @click="taskStore.clearLogs()">
        <Trash2 class="w-4 h-4 mr-1" />
        {{ t('work.clear') }}
      </Button>
      <Button variant="ghost" size="sm" @click="copyAll">
        <Copy class="w-4 h-4 mr-1" />
        {{ t('work.copy') }}
      </Button>
      <Button variant="ghost" size="sm" @click="saveToFile">
        <Download class="w-4 h-4 mr-1" />
        {{ t('work.save') }}
      </Button>
    </div>
    <div ref="logContainer" class="max-h-[500px] overflow-y-auto bg-zinc-900 rounded px-3 py-3 font-mono text-[13px] leading-relaxed">
      <div
        v-for="(entry, index) in taskStore.logs"
        :key="index"
        class="whitespace-pre-wrap break-all"
        :class="levelClass(entry.level)"
      >
        [{{ entry.timestamp }}] [{{ entry.level }}] {{ entry.message }}
      </div>
      <div v-if="taskStore.logs.length === 0" class="text-zinc-500 text-center py-5">
        {{ t('work.noLogs') }}
      </div>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ref, watch, nextTick } from 'vue'
import { RefreshCw, Trash2, Copy, Download } from 'lucide-vue-next'
import { useToast } from '@/components/ui/toast'
import { useTaskStore } from '../stores/task'
import Dialog from '@/components/ui/Dialog.vue'
import Button from '@/components/ui/Button.vue'

const { t } = useI18n()
const { toast } = useToast()

const props = defineProps<{
  visible: boolean
}>()

defineEmits<{
  'update:visible': [value: boolean]
}>()

const taskStore = useTaskStore()
const logContainer = ref<HTMLDivElement>()

function levelClass(level: string): string {
  switch (level.toLowerCase()) {
    case 'debug':
      return 'text-zinc-500'
    case 'info':
      return 'text-sky-400'
    case 'warn':
    case 'warning':
      return 'text-amber-400'
    case 'error':
      return 'text-red-400'
    default:
      return 'text-zinc-400'
  }
}

function scrollToBottom() {
  nextTick(() => {
    if (logContainer.value) {
      logContainer.value.scrollTop = logContainer.value.scrollHeight
    }
  })
}

async function handleRefresh() {
  await taskStore.fetchLogs()
  scrollToBottom()
}

function formatLogText(): string {
  return taskStore.logs
    .map((e) => `[${e.timestamp}] [${e.level.toUpperCase()}] ${e.message}`)
    .join('\n')
}

async function copyAll() {
  const text = formatLogText()
  if (!text) {
    toast({ description: 'No logs to copy', variant: 'destructive' })
    return
  }
  try {
    await navigator.clipboard.writeText(text)
    toast({ description: 'Logs copied to clipboard' })
  } catch {
    toast({ description: 'Failed to copy logs', variant: 'destructive' })
  }
}

function saveToFile() {
  const text = formatLogText()
  if (!text) {
    toast({ description: 'No logs to save', variant: 'destructive' })
    return
  }
  const blob = new Blob([text], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `cratehop-logs-${new Date().toISOString().replace(/[:.]/g, '-')}.txt`
  a.click()
  URL.revokeObjectURL(url)
}

watch(
  () => props.visible,
  (val) => {
    if (val) {
      taskStore.fetchLogs().then(scrollToBottom)
    }
  }
)

watch(
  () => taskStore.logs.length,
  () => {
    scrollToBottom()
  }
)
</script>
