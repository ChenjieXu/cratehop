<template>
  <div class="min-w-0">
    <template v-if="taskStore.taskStatus">
      <!-- Progress Header -->
      <div class="flex items-center justify-between mb-2">
        <div class="flex gap-3 text-xs text-muted-foreground">
          <span>{{ t('progress.total') }}: <b class="font-semibold">{{ taskStore.taskStatus.totalImages }}</b></span>
          <span>{{ t('progress.done') }}: <b class="font-semibold text-success">{{ taskStore.taskStatus.completedImages }}</b></span>
          <span>{{ t('progress.failed') }}: <b class="font-semibold text-destructive">{{ taskStore.taskStatus.failedImages }}</b></span>
          <span>{{ t('progress.skipped') }}: <b>{{ taskStore.taskStatus.skippedImages }}</b></span>
          <span v-if="taskStore.taskStatus.cancelledImages">{{ t('progress.cancelled') }} <b>{{ taskStore.taskStatus.cancelledImages }}</b></span>
          <span>{{ Math.floor(taskStore.overallProgress) }}%</span>
        </div>
      </div>
      <!-- Overall Progress Bar -->
      <div class="mb-5">
        <Progress :value="taskStore.taskStatus?.overallProgress ?? 0" class="h-[3px]" />
      </div>

      <!-- Per-Image Task List -->
      <div class="flex flex-col gap-3">
        <Card v-for="task in taskStore.taskStatus.tasks" :key="task.id">
          <CardContent class="p-3.5">
            <!-- Header -->
            <div class="flex items-center justify-between mb-2.5">
              <span class="font-medium text-sm text-foreground truncate mr-2">{{ task.imageName }}:{{ task.imageTag }}</span>
              <Badge :variant="statusBadgeVariant(task.status)">{{ t('progress.' + task.status) }}</Badge>
            </div>

            <!-- Step Indicators -->
            <div class="flex gap-5 mb-2.5">
              <div v-for="(step, index) in stepDefinitions" :key="step" class="flex items-center gap-1.5">
                <span
                  class="w-2.5 h-2.5 rounded-full inline-block transition-colors duration-300"
                  :class="[stepDotClass(task, index), { 'animate-pulse-dot': isStepActive(task, index) }]"
                />
                <span class="text-xs text-muted-foreground">{{ t('progress.' + step) }}</span>
              </div>
            </div>

            <!-- Current Step Progress -->
            <div v-if="isTaskInProgress(task)" class="mb-1.5">
              <Progress
                :value="task.progress"
                class="h-2.5"
              />
            </div>

            <!-- Speed Display -->
            <div v-if="task.speed > 0 && task.status === 'transferring'" class="text-xs text-muted-foreground flex items-center gap-1 mb-1">
              <span class="inline-block w-1.5 h-1.5 rounded-full bg-blue-500 animate-pulse" />
              {{ formatSpeed(task.speed) }}
            </div>

            <!-- Error Message -->
            <div v-if="task.status === 'failed' && task.error" class="text-xs text-red-500 mt-1.5 break-words bg-red-500/10 rounded px-2 py-1">
              {{ task.error }}
            </div>
          </CardContent>
        </Card>
      </div>
    </template>

    <!-- Empty State -->
    <div v-else class="py-10 text-center text-muted-foreground">
      {{ t('progress.noTask') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { models } from '../../wailsjs/go/models'
import { useTaskStore } from '../stores/task'
import { formatSpeed } from '../utils/format'
import Card from '@/components/ui/Card.vue'
import CardContent from '@/components/ui/CardContent.vue'
import Badge from '@/components/ui/Badge.vue'
import Progress from '@/components/ui/Progress.vue'

const { t } = useI18n()
const taskStore = useTaskStore()

const stepDefinitions = ['pull', 'save', 'transfer', 'load']

function statusBadgeVariant(status: string): 'default' | 'success' | 'warning' | 'destructive' | 'secondary' | 'outline' {
  switch (status) {
    case 'completed':
      return 'success'
    case 'failed':
      return 'destructive'
    case 'pulling':
    case 'saving':
    case 'transferring':
    case 'loading':
      return 'warning'
    case 'pending':
    case 'skipped':
    case 'cancelled':
      return 'secondary'
    default:
      return 'secondary'
  }
}

function getStepStatus(task: models.ImageTask, index: number): string {
  if (task.steps && task.steps[index]) {
    return task.steps[index].status
  }
  return 'pending'
}

function stepDotClass(task: models.ImageTask, index: number): string {
  const status = getStepStatus(task, index)
  switch (status) {
    case 'completed':
      return 'bg-green-500'
    case 'failed':
      return 'bg-red-500'
    case 'pulling':
    case 'saving':
    case 'transferring':
    case 'loading':
      return 'bg-blue-500'
    default:
      return 'bg-muted-foreground/30'
  }
}

function isStepActive(task: models.ImageTask, index: number): boolean {
  if (!isTaskInProgress(task)) return false
  const status = getStepStatus(task, index)
  return ['pulling', 'saving', 'transferring', 'loading'].includes(status)
}

function isTaskInProgress(task: models.ImageTask): boolean {
  return ['pulling', 'saving', 'transferring', 'loading'].includes(task.status)
}
</script>
