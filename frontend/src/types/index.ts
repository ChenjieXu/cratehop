// Event name constants matching Go events package
export const EventTaskProgress = 'TaskProgress'
export const EventTaskStatusChanged = 'TaskStatusChanged'
export const EventTaskCompleted = 'TaskCompleted'
export const EventTaskFailed = 'TaskFailed'
export const EventLogMessage = 'LogMessage'

// Event data interfaces
export interface TaskProgressData {
  taskId: string
  imageName: string
  step: string
  progress: number
  speed: number
  message: string
}

export interface TaskStatusChangedData {
  taskId: string
  imageName: string
  oldStatus: string
  newStatus: string
}

export interface TaskCompletedData {
  inventoryError?: string
  taskId: string
  totalImages: number
  completedImages: number
  failedImages: number
  skippedImages: number
  cancelledImages: number
  duration: number
}

export interface TaskFailedData {
  taskId: string
  imageName: string
  error: string
}

export interface LogMessageData {
  level: string
  message: string
  timestamp: string
}

export interface ImageItem {
  name: string
  tag: string
  fullName: string
  remoteExists?: boolean
  selected: boolean
}
