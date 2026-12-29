<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Archive, Zap, Folder, Minus, Plus } from 'lucide-vue-next'
import type { models } from '../../wailsjs/go/models'
import Switch from './ui/Switch.vue'
const o = defineModel<models.TransferOptions>({ required:true })
const { t } = useI18n()
const flags = ['skipExisting','compress','cleanupAfterLoad','useSudo','resume'] as const
function mode(stream:boolean) {
  o.value.stream = stream
  if (stream) {
    o.value.useSudo = false
    o.value.resume = false
  }
}
</script>
<template>
  <div class="mode">
    <button :aria-pressed="!o.stream" @click="mode(false)"><Archive />{{ t('work.archive') }}</button>
    <button :aria-pressed="o.stream" @click="mode(true)"><Zap />{{ t('work.stream') }}</button>
  </div>
  <p v-if="o.stream" class="note">{{ t('work.streamHint') }}</p>
  <label v-else class="directory">{{ t('sidebar.remotePath') }}
    <span><Folder /><input v-model.trim="o.remotePath" placeholder="/tmp" :aria-invalid="!o.remotePath.startsWith('/')" /></span>
  </label>
  <div class="setting">{{ t('sidebar.concurrency') }}
    <div class="stepper">
      <button :disabled="o.concurrency<=1" aria-label="−" @click="o.concurrency--"><Minus /></button>
      <strong>{{ o.concurrency }}</strong>
      <button :disabled="o.concurrency>=10" aria-label="+" @click="o.concurrency++"><Plus /></button>
    </div>
  </div>
  <template v-for="key in flags" :key="key">
    <label v-if="!o.stream || key==='compress' || key==='skipExisting'" class="setting">
      {{ t('sidebar.'+(key==='cleanupAfterLoad' ? 'cleanup' : key)) }}
      <Switch v-model:checked="o[key]" />
    </label>
  </template>
  <p v-if="!o.stream && o.resume" class="note">{{ t('work.resumeHint') }}</p>
</template>
