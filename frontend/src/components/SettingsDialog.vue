<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Dialog from './ui/Dialog.vue'
import { GetSettings, UpdateSettings, LoadConfig } from '../../wailsjs/go/main/App'
import { useHostStore, isStaleConfig } from '@/stores/host'

const hosts = useHostStore()
const { t } = useI18n()
const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ 'update:open': [value: boolean] }>()
const timeout = ref(10)
const level = ref('INFO')
const error = ref('')
const busy = ref(false)
const ready = ref(false)
async function load(reload=false) {
  ready.value = false
  busy.value = true
  error.value = ''
  try {
    if (reload) {
      try { await LoadConfig() }
      finally { await hosts.fetchHosts() }
    }
    const settings = await GetSettings()
    timeout.value = settings.timeout
    level.value = settings.level.toUpperCase()
    ready.value = true
  } catch (e) { error.value = String(e) }
  finally { busy.value = false }
}
watch(() => props.open, open => { if (open) void load() })
async function save() {
  if (!ready.value || busy.value || hosts.loadFailed) return
  busy.value = true
  try { await UpdateSettings(timeout.value, level.value); emit('update:open', false) }
  catch (e) {
    if (isStaleConfig(e)) ready.value = false
    error.value = String(e)
  }
  finally { busy.value = false }
}
</script>
<template>
  <Dialog :open="open" :title="t('work.settings')" @update:open="!busy && emit('update:open',$event)">
    <form class="host-form" @submit.prevent="save">
      <label>{{ t('work.timeout') }}<input type="number" v-model.number="timeout" :disabled="busy || !ready" required min="1" max="300" /></label>
      <label>{{ t('work.level') }}<select v-model="level" :disabled="busy || !ready"><option v-for="v in ['DEBUG','INFO','WARN','ERROR']" :key="v">{{ v }}</option></select></label>
      <p v-if="hosts.loadFailed" role="alert" class="wide text-destructive">{{ t('hosts.loadFailed') }}</p>
      <p v-else-if="error" class="wide text-destructive">{{ isStaleConfig(error) ? t('hosts.stale') : error }}</p>
      <div class="wide flex justify-end gap-2 mt-3">
        <button type="button" class="action" :disabled="busy" @click="load(true)">{{ t('work.reload') }}</button>
        <button class="action primary" :disabled="busy || !ready || hosts.loadFailed">{{ t('work.save') }}</button>
      </div>
    </form>
  </Dialog>
</template>
