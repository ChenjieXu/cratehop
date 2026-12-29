<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { HardDrive, FileUp, Plus, Box, LoaderCircle, Copy } from 'lucide-vue-next'
import { GetLocalImages } from '../../wailsjs/go/main/App'
import type { models } from '../../wailsjs/go/models'
import { useImageStore } from '@/stores/image'
import { useToast } from './ui/toast'
import { readManifest } from '@/utils/manifest'
import ManifestPreview from './ManifestPreview.vue'

const images = useImageStore()
const { t } = useI18n()
const { toast } = useToast()
const input = ref('')
const loading = ref(false)
const reading = ref(false)
const file = ref<HTMLInputElement>()
const preview = shallowRef<{name:string, manifest:models.Manifest}>()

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

async function read(source: string | File, name?: string) {
  if (reading.value || preview.value) return
  reading.value = true
  try {
    const manifest = await readManifest(source)
    if (name) {
      preview.value = {name, manifest}
      return
    }
    const issue = manifest.issues?.[0]
    if (issue || !manifest.images?.length) {
      toast({title:t('manifest.' + (issue?.code || 'empty')), variant:'destructive'})
      return
    }
    if (!images.batchImport(manifest)) toast({title:t('work.duplicate')})
    input.value = ''
  } catch (e) {
    const code = e instanceof Error ? e.message : String(e)
    const reason = code === 'image list exceeds 10000 entries' ? 'tooMany'
      : code === 'image list exceeds 1 MiB' ? 'tooLarge'
      : ['tooLarge','encoding','extension'].includes(code) ? code : 'readError'
    toast({title:t('manifest.' + reason), variant:'destructive'})
  } finally {
    reading.value = false
  }
}

function importFile() {
  const item = file.value?.files?.[0]
  if (!item || !file.value) return
  file.value.value = ''
  return read(item, item.name)
}

function confirm() {
  if (!preview.value) return
  const n = images.batchImport(preview.value.manifest)
  preview.value = undefined
  if (n) toast({title:t('manifest.imported', {n}), variant:'success'})
}

async function copy() {
  try {
    const { count, needsSplit } = await images.copySelected()
    if (count) toast({
      title:t('manifest.copied', {n:count}),
      description:needsSplit ? t('manifest.split') : undefined,
      variant:needsSplit ? 'warning' : 'success',
    })
  } catch {
    toast({title:t('manifest.copyError'), variant:'destructive'})
  }
}

function previewExample(text:string) {
  return read(text, 'examples/images.txt')
}

defineExpose({previewExample})
</script>

<template>
  <div class="queue-head">
    <h1>{{ t('work.queue') }} <small>{{ images.images.length }}</small></h1>
    <button class="action" :disabled="loading" @click="local">
      <LoaderCircle v-if="loading" class="animate-spin" /><HardDrive v-else />{{ t('work.local') }}
    </button>
    <button class="action" :disabled="reading" :title="t('manifest.format')" @click="file?.click()">
      <FileUp />{{ t('work.import') }}
    </button>
    <button class="action" :disabled="!images.selectedImages.length" :title="t('manifest.copyHint')" @click="copy">
      <Copy />{{ t('manifest.copy') }}
    </button>
    <input ref="file" type="file" hidden accept=".txt,.list" @change="importFile" />
  </div>
  <form class="reference" @submit.prevent="input.trim() && read(input)">
    <Box /><input v-model="input" :readonly="reading" :placeholder="t('work.reference')" :aria-label="t('images.image')" spellcheck="false" />
    <button type="submit" :disabled="reading || !input.trim()"><Plus />{{ t('images.add') }}</button>
  </form>
  <ManifestPreview v-if="preview" v-bind="preview" @cancel="preview=undefined" @confirm="confirm" />
</template>

<style scoped>
@media (max-width:1050px) {
  .queue-head {gap:6px}
  .queue-head .action {padding:0 9px;gap:5px;font-size:12px}
  .queue-head h1 {white-space:nowrap;font-size:21px;gap:6px}
}
</style>
