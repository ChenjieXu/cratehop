import { defineStore } from 'pinia'
import { ref, computed, watch, toRaw } from 'vue'
import { formatDuration } from '../utils/format'
import { models } from '../../wailsjs/go/models'
import {
  StartTransfer,
  StopTransfer,
  GetTaskStatus,
  GetLogs,
} from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import {
  EventTaskProgress,
  EventTaskStatusChanged,
  EventTaskCompleted,
  EventTaskFailed,
  EventLogMessage,
} from '../types'
import type {
  TaskProgressData,
  TaskStatusChangedData,
  TaskCompletedData,
  TaskFailedData,
  LogMessageData,
} from '../types'

export interface LogEntry {
  level: string
  message: string
  timestamp: string
}

export interface HistoryRecord {
  id: string
  time: string
  status: 'success' | 'partial' | 'failed' | 'cancelled'
  host: string
  total: number
  completed: number
  failed: number
  skipped: number
  cancelled: number
  duration: string
}

const terminal = new Set(['completed', 'failed', 'skipped', 'cancelled'])

// Compare individual task IDs and terminal counts before deduplicating image references.
function completeSnapshot(status: models.TaskStatus, expected: models.TaskStatus, record?: HistoryRecord) {
  const summary = record ?? {
    total:expected.totalImages, completed:expected.completedImages, skipped:expected.skippedImages,
    failed:expected.failedImages, cancelled:expected.cancelledImages ?? 0,
  }
  if (!status.id || status.id !== expected.id || status.isRunning !== false ||
    status.totalImages !== summary.total || status.tasks?.length !== summary.total ||
    status.completedImages !== summary.completed || status.skippedImages !== summary.skipped ||
    status.failedImages !== summary.failed || (status.cancelledImages ?? 0) !== summary.cancelled) return false
  const ids = new Map<string, models.ImageTask>()
  const counts = new Map<string, number>()
  for (const task of status.tasks) {
    if (!task.id || ids.has(task.id) || !terminal.has(task.status)) return false
    if (!task.imageName || !task.imageTag || task.imageName.startsWith('/') ||
      /[\s@]/.test(task.imageName) || /[\s@:/]/.test(task.imageTag)) return false
    ids.set(task.id, task)
    counts.set(task.status, (counts.get(task.status) ?? 0) + 1)
  }
  if (status !== expected) {
    for (const row of expected.tasks ?? []) {
      const current = ids.get(row.id)
      if (!current || current.imageName !== row.imageName || current.imageTag !== row.imageTag) return false
    }
  }
  return (counts.get('completed') ?? 0) === summary.completed &&
    (counts.get('skipped') ?? 0) === summary.skipped &&
    (counts.get('failed') ?? 0) === summary.failed &&
    (counts.get('cancelled') ?? 0) === summary.cancelled
}

export const useTaskStore = defineStore('task', () => {
  const taskStatus = ref<models.TaskStatus | null>(null)
  const logs = ref<LogEntry[]>([])
  const history = ref<HistoryRecord[]>([])

  const isRunning = computed(() => taskStatus.value?.isRunning ?? false)
  const overallProgress = computed(() => taskStatus.value?.overallProgress ?? 0)

  const tasksById = computed(() => new Map(taskStatus.value?.tasks?.map(task => [task.id, task])))
  const totalSpeed = ref(0)
  const stream = ref(false)
  const target = ref('')
  const settled = computed(() => {
    const s = taskStatus.value
    return s ? s.completedImages + s.skippedImages + s.failedImages + (s.cancelledImages ?? 0) : 0
  })
  watch(taskStatus, batch => {
    totalSpeed.value = batch?.tasks?.reduce((sum, task) => sum + (task.speed || 0), 0) ?? 0
  }, { flush: 'sync' })
  let requestId = 0
  let eventVersion = 0
  let listening = false
  // Native events may arrive before the initial snapshot crosses the Wails bridge.
  let starting: { events: Array<() => void>, completion?: TaskCompletedData } | undefined

  function activeTask(id: string) {
    const task = tasksById.value.get(id)
    if (!task || !isRunning.value || terminal.has(task.status)) return
    return task
  }

  function updateProgress(task: models.ImageTask, progress: number, speed: number) {
    const batch = taskStatus.value
    if (!batch?.totalImages) return
    const delta = (progress - task.progress) / batch.totalImages
    batch.overallProgress = Math.min(100, Math.max(0, batch.overallProgress + delta))
    totalSpeed.value += speed - (task.speed || 0)
    task.progress = progress
    task.speed = speed
  }

  function progress(data: TaskProgressData) {
    if (starting) return void starting.events.push(() => progress(data))
    const task = activeTask(data?.taskId)
    if (!task) return
    eventVersion++
    const index = task.steps.findIndex(step => step.name === data.step)
    if (index !== -1) {
      const step = task.steps[index]
      const current = task.steps.findIndex(step => step.name === task.status)
      // The bridge gives image-wide progress. Each pipeline stage has equal weight.
      const pct = Math.min(100, Math.max(0, data.progress * task.steps.length - index * 100))
      if (step.status === 'completed' && pct < 100) return
      step.message = data.message
      step.progress = pct
      step.status = pct === 100 ? 'completed' : data.step
      // Stream export can finish while upload remains active.
      if (index < current) return
      task.status = data.step
    }
    updateProgress(task, data.progress, data.speed)
  }

  function changeStatus(data: TaskStatusChangedData) {
    if (starting) return void starting.events.push(() => changeStatus(data))
    const batch = taskStatus.value
    const task = activeTask(data?.taskId)
    if (!batch || !task) return
    const active = task.steps.find(step => step.name === task.status)
    const next = task.steps.find(step => step.name === data.newStatus)
    if (next && active && task.steps.indexOf(next) < task.steps.indexOf(active)) return
    eventVersion++
    task.status = data.newStatus
    if (next && next.status !== 'completed') next.status = next.name
    if (terminal.has(task.status)) {
      for (const step of task.steps) {
        if (step.status === 'pending' || step.status === 'completed') continue
        step.status = task.status === 'failed' && step !== active ? 'cancelled' : task.status
      }
    }
    switch (task.status) {
      case 'completed':
        batch.completedImages++
        updateProgress(task, 100, 0)
        break
      case 'skipped':
        batch.skippedImages++
        updateProgress(task, 100, 0)
        break
      case 'failed':
        batch.failedImages++
        updateProgress(task, 0, 0)
        break
      case 'cancelled':
        batch.cancelledImages = (batch.cancelledImages || 0) + 1
        updateProgress(task, task.progress, 0)
        break
      default:
        updateProgress(task, task.progress, 0)
    }
  }

  function failed(data: TaskFailedData) {
    if (starting) return void starting.events.push(() => failed(data))
    const task = tasksById.value.get(data?.taskId)
    if (task) {
      eventVersion++
      task.error = data.error
    }
  }

  async function completed(data: TaskCompletedData) {
    if (!data || history.value.some(record => record.id === data.taskId)) return
    if (starting && taskStatus.value?.id !== data.taskId) {
      starting.completion = data
      return
    }
    const status = data.cancelledImages ? 'cancelled'
      : !data.failedImages ? 'success'
      : data.completedImages ? 'partial' : 'failed'
    addHistoryRecord({
      id: data.taskId,
      time: new Date().toLocaleString(),
      status,
      host: taskStatus.value?.id === data.taskId ? target.value : '',
      total: data.totalImages,
      completed: data.completedImages,
      failed: data.failedImages,
      skipped: data.skippedImages,
      cancelled: data.cancelledImages ?? 0,
      duration: formatDuration(Math.round(data.duration)),
    })
    // StopTransfer may already have supplied the final snapshot.
    if (taskStatus.value && (taskStatus.value.id !== data.taskId || !taskStatus.value.isRunning)) return
    // Cancellation and inventory failures have no per-image events. Prefer the full native snapshot,
    // but keep unfinished rows retryable if the bridge cannot deliver it.
    await refreshStatus().catch(() => undefined)
    const batch = taskStatus.value
    if (!batch?.isRunning || batch.id !== data.taskId) return
    if (data.inventoryError && data.failedImages === data.totalImages && data.totalImages === batch.totalImages) {
      for (const task of batch.tasks) {
        if (task.status !== 'pending') continue
        task.status = 'failed'
        task.error = data.inventoryError
      }
    } else if (data.cancelledImages && batch.totalImages - settled.value === data.cancelledImages) {
      for (const task of batch.tasks) {
        if (!terminal.has(task.status)) {
          changeStatus({ taskId: task.id, imageName: task.imageName, oldStatus: task.status, newStatus: 'cancelled' })
        }
      }
    }
    batch.isRunning = false
    batch.completedImages = data.completedImages
    batch.skippedImages = data.skippedImages
    batch.failedImages = data.failedImages
    batch.cancelledImages = data.cancelledImages ?? 0
    totalSpeed.value = 0
  }

  function initEventListeners() {
    if (listening) return
    listening = true
    EventsOn(EventTaskProgress, progress)
    EventsOn(EventTaskStatusChanged, changeStatus)
    EventsOn(EventTaskFailed, failed)
    EventsOn(EventTaskCompleted, completed)

    EventsOn(EventLogMessage, (data: LogMessageData) => {
      if (data) {
        logs.value.push({
          level: data.level ?? 'info',
          message: data.message ?? '',
          timestamp: data.timestamp ?? new Date().toISOString(),
        })
        if (logs.value.length > 500) {
          // Copy raw entries once instead of reading 500 reactive proxies per event.
          logs.value = toRaw(logs.value).slice(-500)
        }
      }
    })
  }

  async function startTransfer(
    hostId: string,
    images: models.ImageInfo[],
    options: models.TransferOptions,
    hostName = '',
  ) {
    const queued: NonNullable<typeof starting> = { events: [] }
    starting = queued
    let initial: models.TaskStatus
    try {
      initial = await StartTransfer(hostId, images, options)
    } finally {
      starting = undefined
    }
    stream.value = !!options.stream
    target.value = hostName
    requestId++
    taskStatus.value = initial
    for (const event of queued.events) event()
    if (queued.completion?.taskId === initial.id) await completed(queued.completion)
  }

  async function stopTransfer() {
    await StopTransfer()
    await refreshStatus()
  }

  async function finalResults() {
    const batch = taskStatus.value
    if (!batch || batch.isRunning) return
    const valid = (status: models.TaskStatus) => taskStatus.value === batch &&
      completeSnapshot(status, batch, history.value.find(record => record.id === batch.id))
    if (valid(batch)) return batch.tasks
    // A completion event may carry only the counts. Never substitute a different batch.
    const refreshed = await refreshStatus(valid).catch(() => undefined)
    if (refreshed && refreshed === taskStatus.value) return refreshed.tasks
  }

  async function refreshStatus(accept?: (status: models.TaskStatus) => boolean) {
    const request = ++requestId
    const version = eventVersion
    const status = await GetTaskStatus()
    // A final snapshot supersedes late progress. Running snapshots must not
    // overwrite newer per-image events while crossing the native bridge.
    if (!status || request !== requestId) return
    if (status.isRunning && (version !== eventVersion || history.value.some(record => record.id === status.id))) return
    if (accept && !accept(status)) return
    taskStatus.value = status
    return taskStatus.value
  }

  async function fetchLogs() {
    const entries = await GetLogs()
    if (entries) {
      logs.value = entries.map((e: any) => ({
        level: e.level ?? '',
        message: e.message ?? '',
        timestamp: e.timestamp ?? '',
      }))
    }
  }

  function clearLogs() {
    logs.value = []
  }

  function addHistoryRecord(record: HistoryRecord) {
    history.value.unshift(record)
    if (history.value.length > 100) {
      history.value = history.value.slice(0, 100)
    }
  }

  return {
    taskStatus,
    stream,
    target,
    settled,
    totalSpeed,
    logs,
    history,
    isRunning,
    overallProgress,
    initEventListeners,
    startTransfer,
    stopTransfer,
    refreshStatus,
    finalResults,
    fetchLogs,
    clearLogs,
    addHistoryRecord,
  }
})
