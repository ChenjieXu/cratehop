<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Box, CircleCheck, CircleX, Ban, SkipForward, LoaderCircle } from 'lucide-vue-next'
import type { models } from '../../wailsjs/go/models'
import { formatBytes, formatSpeed } from '@/utils/format'

const { t } = useI18n()
const props = defineProps<{task:models.ImageTask, stream:boolean}>()
const blocked = computed(() => props.task.status === 'failed' && props.task.error?.startsWith('remote inventory unavailable'))
const stages = ['pull','save','transfer','load']
const active = computed(() => props.task.steps.find(s => s.name === props.task.status))
const streaming = computed(() => props.stream || active.value?.message?.startsWith('Streaming image'))
const detail = computed(() => {
  const message = active.value?.message ?? ''
  const bytes = /^(Streaming image:|Resuming upload at) (\d+) bytes$/.exec(message)
  if (bytes) return t(bytes[1] === 'Streaming image:' ? 'progress.sent' : 'progress.resuming',
    {size: formatBytes(Number(bytes[2]))})
  switch (message) {
    case 'Verifying archive': return t('progress.verifying')
    case 'Connecting to remote': return t('progress.connecting')
    case 'Checking local image': return t('progress.checking')
    case 'Waiting for remote docker load': return t('progress.waiting')
    case 'Streaming image to docker load': return t('work.stream')
    case 'Preparing image stream': return t('progress.prepare')
    case 'Uploading archive': return t('progress.uploaded', {pct: Math.floor(active.value!.progress)})
    default: return ''
  }
})
</script>

<template>
  <article :data-state="task.status">
    <div class="title">
      <Box/><strong :title="task.imageName + ':' + task.imageTag">{{ task.imageName }}:{{ task.imageTag }}</strong>
      <span v-if="task.speed > 0 && task.status==='transferring'" class="rate">{{ formatSpeed(task.speed) }}</span>
      <span class="label">
        <CircleCheck v-if="task.status==='completed'"/><CircleX v-else-if="task.status==='failed'"/>
        <Ban v-else-if="task.status==='cancelled'"/><SkipForward v-else-if="task.status==='skipped'"/>
        <LoaderCircle v-else-if="active" class="animate-spin"/>
        {{ t('progress.'+task.status) }}
      </span>
    </div>
    <div v-if="!blocked && task.status!=='skipped' && task.status!=='pending'" class="stages">
      <div v-for="(step,i) in task.steps" :key="step.name"
        :class="step.status === step.name ? 'active' : step.status">
        <div class="track">
          <i v-if="step.status==='completed'" class="full"/>
          <i v-else-if="step.status===step.name && (!step.progress || streaming)" class="moving"/>
          <i v-else-if="step.progress>0" :style="{width:step.progress+'%'}"/>
        </div>
        {{ t('progress.'+stages[i]) }}
        <span v-if="step.status==='failed' || step.status==='cancelled'"> · {{ t('progress.'+step.status) }}</span>
      </div>
    </div>
    <p v-if="detail" class="detail">{{ detail }}</p>
    <p v-if="task.status==='failed' && task.error" class="reason">{{ blocked ? t('review.blocked') : task.error }}</p>
  </article>
</template>

<style scoped>
article {padding:15px 18px;--alert:#ba3643}
.dark article {--alert:#ff9da5}
article+article {border-top:1px solid var(--color-border)}
.title,.label {display:flex;gap:8px;align-items:center;color:var(--color-muted-foreground)}
.title strong {color:var(--color-foreground);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;margin-right:auto;font-weight:600}
.label,.rate {white-space:nowrap;font-size:12px}
.label {gap:5px;font-weight:600}
.label svg {width:14px}
.rate {font-variant-numeric:tabular-nums;margin-right:10px}
.title:has(.animate-spin) .label,.active {color:var(--color-primary)}
[data-state=completed] .label,.completed {color:var(--color-success)}
[data-state=failed] .label,.failed,.reason {color:var(--alert)}
.stages {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:7px;margin-top:13px;color:var(--color-muted-foreground);font-size:11px}
.track {height:4px;border-radius:4px;overflow:hidden;background:var(--color-border);margin-bottom:5px}
.track i {display:block;height:100%;background:currentColor;border-radius:inherit}
.failed .track {background:currentColor}
.moving {width:38%;animation:slide 1.3s ease-in-out infinite alternate}
@keyframes slide {to {transform:translateX(163%)}}
.detail,.reason {font-size:12px;margin-top:9px}
.detail {color:var(--color-muted-foreground)}
.reason {padding:9px 12px;border-radius:7px;background:color-mix(in srgb,currentColor 7%,transparent);white-space:pre-wrap;overflow-wrap:anywhere;max-height:140px;overflow:auto;font-family:ui-monospace,monospace}
</style>
