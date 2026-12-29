<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { HardDrive, FileUp, Plus, Box, LoaderCircle } from 'lucide-vue-next'
import { GetLocalImages } from '../../wailsjs/go/main/App'
import { useImageStore } from '@/stores/image'
import { useToast } from './ui/toast'
const images = useImageStore()
const { t } = useI18n()
const { toast } = useToast()
const input = ref('')
const loading = ref(false)
const file = ref<HTMLInputElement>()
async function local() {
  loading.value = true
  try {
    const rows = await GetLocalImages() ?? []
    images.mergeLocal(rows)
    if (!rows.length) toast({title:t('work.noLocal')})
  } catch (e) {
    toast({title:t('work.dockerError'), description:String(e), variant:'destructive'})
  } finally { loading.value = false }
}
function add(text:string) {
  if (!text.trim()) return
  const before = images.images.length
  images.batchImport(text)
  if (before===images.images.length) toast({ title:t('work.duplicate') })
  input.value = ''
}
async function importText() {
  const item = file.value?.files?.[0]
  if (!item || !file.value) return
  file.value.value = ''
  try { add(await item.text()) } catch (e) { toast({ title:String(e), variant:'destructive' }) }
}
</script>

<template>
  <div class="queue-head">
    <h1>{{ t('work.queue') }} <small>{{ images.images.length }}</small></h1>
    <button class="action" :disabled="loading" @click="local">
      <LoaderCircle v-if="loading" class="animate-spin" /><HardDrive v-else />{{ t('work.local') }}
    </button>
    <button class="action" @click="file?.click()"><FileUp />{{ t('work.import') }}</button>
    <input ref="file" type="file" hidden accept=".txt,.list,text/plain" @change="importText" />
  </div>
  <form class="reference" @submit.prevent="add(input)">
    <Box /><input v-model="input" :placeholder="t('work.reference')" :aria-label="t('images.image')" spellcheck="false" />
    <button type="submit" :disabled="!input.trim()"><Plus />{{ t('images.add') }}</button>
  </form>
</template>
