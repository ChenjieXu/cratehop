import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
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

function debounce(fn: () => void, delay: number): () => void {
  let timer: ReturnType<typeof setTimeout> | null = null
  return () => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => {
      timer = null
      fn()
    }, delay)
  }
}

export const useTaskStore = defineStore('task', () => {
  const taskStatus = ref<models.TaskStatus | null>(null)
  const logs = ref<LogEntry[]>([])
  const history = ref<HistoryRecord[]>([])

  const isRunning = computed(() => taskStatus.value?.isRunning ?? false)
  const overallProgress = computed(() => taskStatus.value?.overallProgress ?? 0)

  const tasksById = computed(() => new Map(taskStatus.value?.tasks.map(task => [task.id, task])))
  const debouncedRefresh = debounce(() => {
    if (isRunning.value) void refreshStatus()
  }, 100)
  let target = ''
  let revision = 0
  let listening = false

  function activeTask(id: string) {
    const task = tasksById.value.get(id)
    if (!task || !isRunning.value || ['completed', 'failed', 'skipped', 'cancelled'].includes(task.status)) return
    return task
  }

  function updateProgress(task: models.ImageTask, progress: number, speed: number) {
    const batch = taskStatus.value
    if (!batch?.totalImages) return
    // Each image carries equal weight. Only this image's contribution changed.
    const delta = (progress - task.progress) / batch.totalImages
    batch.overallProgress = Math.min(100, Math.max(0, batch.overallProgress + delta))
    task.progress = progress
    task.speed = speed
  }

  function initEventListeners() {
    if (listening) return
    listening = true
    EventsOn(EventTaskProgress, (data: TaskProgressData) => {
      const task = activeTask(data?.taskId)
      if (task) updateProgress(task, data.progress, data.speed)
    })

    EventsOn(EventTaskStatusChanged, (data: TaskStatusChangedData) => {
      const batch = taskStatus.value
      const task = activeTask(data?.taskId)
      if (!batch || !task) return
      task.status = data.newStatus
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
          task.speed = 0
          break
      }
      debouncedRefresh()
    })

    EventsOn(EventTaskCompleted, async (data: TaskCompletedData) => {
      if (!data || history.value.some(record => record.id === data.taskId)) return
      const status = data.cancelledImages ? 'cancelled'
        : !data.failedImages ? 'success'
        : data.completedImages ? 'partial' : 'failed'
      addHistoryRecord({
        id: data.taskId,
        time: new Date().toLocaleString(),
        status,
        host: target,
        total: data.totalImages,
        completed: data.completedImages,
        failed: data.failedImages,
        skipped: data.skippedImages,
        cancelled: data.cancelledImages ?? 0,
        duration: formatDuration(Math.round(data.duration)),
      })
      await refreshStatus()
    })

    EventsOn(EventTaskFailed, (data: TaskFailedData) => {
      const task = tasksById.value.get(data?.taskId)
      if (task) task.error = data.error
    })

    EventsOn(EventLogMessage, (data: LogMessageData) => {
      if (data) {
        logs.value.push({
          level: data.level ?? 'info',
          message: data.message ?? '',
          timestamp: data.timestamp ?? new Date().toISOString(),
        })
        if (logs.value.length > 500) {
          logs.value = logs.value.slice(-500)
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
    target = hostName
    const initial = await StartTransfer(hostId, images, options)
    // A small batch can finish before Wails returns its initial snapshot.
    if (history.value.some(record => record.id === initial.id)) {
      await refreshStatus()
      return
    }
    revision++
    taskStatus.value = initial
    debouncedRefresh()
  }

  async function stopTransfer() {
    await StopTransfer()
    await refreshStatus()
  }

  async function refreshStatus() {
    const request = ++revision
    const status = await GetTaskStatus()
    if (status && request === revision) {
      taskStatus.value = status
    }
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
    logs,
    history,
    isRunning,
    overallProgress,
    initEventListeners,
    startTransfer,
    stopTransfer,
    refreshStatus,
    fetchLogs,
    clearLogs,
    addHistoryRecord,
  }
})
