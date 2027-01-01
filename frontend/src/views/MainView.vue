<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDark, useToggle } from '@vueuse/core'
import { Copy, Boxes, Activity, History, Moon, Sun, Languages, Terminal, Settings2, ArrowRight, Square, Pause, Play, Server, CheckCheck, SlidersHorizontal, ChevronUp } from 'lucide-vue-next'
import HostConfig from '@/components/HostConfig.vue'
import SidebarOptions from '@/components/SidebarOptions.vue'
import TransferReview from '@/components/TransferReview.vue'
import { maxBatchImages } from '@/utils/manifest'
import ImageInput from '@/components/ImageInput.vue'
import sampleList from '../../../examples/images.txt?raw'
import ImageTable from '@/components/ImageTable.vue'
import ProgressPanel from '@/components/ProgressPanel.vue'
import HistoryView from './HistoryView.vue'
import LogWindow from '@/components/LogWindow.vue'
import SettingsDialog from '@/components/SettingsDialog.vue'
import { useHostStore, configErrorText, sameTarget } from '@/stores/host'
import { useImageStore } from '@/stores/image'
import { useTaskStore } from '@/stores/task'
import { useToast } from '@/components/ui/toast'
import { formatBytes } from '@/utils/format'
import { models } from '../../wailsjs/go/models'
import { PauseTransfer, ResumeTransfer } from '../../wailsjs/go/main/App'

const { t, locale } = useI18n()
const dark = useDark()
const toggleDark = useToggle(dark)
const { toast } = useToast()
const hosts = useHostStore()
const images = useImageStore()
const tasks = useTaskStore()
const imageInput = ref<InstanceType<typeof ImageInput>>()
const tab = ref('images')
const tabs = [{ id:'images', icon:Boxes }, { id:'tasks', icon:Activity }, { id:'history', icon:History }]
const logs = ref(false)
const settings = ref(false)
const pending = ref(false)
const paused = ref(false)
const stopping = ref(false)
const locked = computed(() => pending.value || tasks.isRunning)
const options = ref(new models.TransferOptions({
  compress:false, compressFormat:'gzip', stream:false, resume:false, concurrency:3,
  skipExisting:true, cleanupAfterLoad:true, remotePath:'/tmp', useSudo:false,
}))
const selected = computed(() => images.selectedImages)
const size = computed(() => selected.value.reduce((n, i) => n + (i.size ?? 0), 0))
const validPath = computed(() => options.value.stream || options.value.remotePath.startsWith('/'))
const reviewing = ref(false)
const lastDestination = shallowRef<models.Host>()
const previous = computed(() => {
  const host = hosts.currentHost
  const last = lastDestination.value
  if (!host || !last || sameTarget(host, last) || tasks.isRunning) return
  const selection = new Set(selected.value.map(image => image.fullName))
  if (tasks.taskStatus?.tasks?.some(task =>
    (task.status === 'failed' || task.status === 'cancelled') &&
    selection.has(task.imageName + ':' + task.imageTag))) return last
})
const tooMany = computed(() => selected.value.length > maxBatchImages)
const canStart = computed(() => !!hosts.currentHost && selected.value.length > 0 && !tooMany.value && validPath.value && !locked.value)
watch(() => hosts.currentHost, () => { reviewing.value = false })

function requestStart() {
  if (!canStart.value) return
  if (images.hiddenSelected || !options.value.skipExisting || previous.value) reviewing.value = true
  else void run('start')
}
watch(() => hosts.currentHost, () => { options.value.useSudo = false }, {flush:'sync'})
function refreshRemote() {
  void images.checkRemoteStatus(hosts.currentHostId, options.value.useSudo)
}
// Adding or removing individual rows only changes membership in this snapshot.
watch([() => hosts.currentHost, () => images.images.length > 0,
  () => options.value.useSudo, () => tasks.history[0]?.id], refreshRemote, { immediate:true })
watch(() => tasks.isRunning, running => {
  if (!running) { paused.value = false; stopping.value = false }
})

async function run(action: 'start'|'pause'|'stop') {
  if (pending.value || (action === 'start' && !canStart.value)) return
  reviewing.value = false
  pending.value = true
  try {
    if (action === 'start') {
      const batch = selected.value.map(i => new models.ImageInfo({ name:i.name, tag:i.tag, size:i.size ?? 0 }))
      const host = hosts.currentHost!
      await tasks.startTransfer(host.id, batch, options.value, host.name)
      lastDestination.value = host
      tab.value = 'tasks'
    } else if (action === 'stop') {
      stopping.value = true
      await tasks.stopTransfer()
    } else {
      await (paused.value ? ResumeTransfer() : PauseTransfer())
      paused.value = tasks.isRunning && !paused.value
    }
  } catch (e) {
    stopping.value = false
    toast({ title:t('work.error'), description:configErrorText(e, t), variant:'destructive' })
  } finally { pending.value = false }
}
async function useUnfinished(action: 'copy' | 'select') {
  if (locked.value) return
  pending.value = true
  try {
    const rows = await tasks.finalResults()
    if (!rows || rows !== tasks.taskStatus?.tasks || tasks.isRunning) {
      toast({ title:t('work.resultsMissing'), variant:'destructive' })
      return
    }
    if (action === 'select') {
      if (images.selectUnfinished(rows)) tab.value = 'images'
      return
    }
    const { count, needsSplit } = await images.copyUnfinished(rows)
    if (count) toast({
      title:t('manifest.copied', {n:count}),
      description:needsSplit ? t('manifest.split') : undefined,
      variant:needsSplit ? 'warning' : 'success',
    })
  } catch {
    toast({ title:t(action === 'copy' ? 'manifest.copyError' : 'work.resultsMissing'), variant:'destructive' })
  } finally { pending.value = false }
}

function language() {
  locale.value = locale.value === 'zh' ? 'en' : 'zh'
  localStorage.setItem('language', locale.value)
}
</script>

<template>
  <div class="workspace">
    <header class="topbar">
      <div class="brand"><img src="../assets/mark.svg" alt="" width="35" /><span>Crate<b>Hop</b></span></div>
      <nav>
        <button v-for="item in tabs" :key="item.id" :aria-current="tab===item.id ? 'page' : undefined" @click="tab=item.id">
          <component :is="item.icon" />{{ t('header.'+item.id) }}
          <i v-if="item.id==='tasks' && tasks.isRunning" class="dot live" />
        </button>
      </nav>
      <div class="tools">
        <button :title="t('work.logs')" @click="logs=true"><Terminal /></button>
        <button title="中文 / English" @click="language"><Languages /></button>
        <button :title="t('work.theme')" @click="toggleDark()"><Sun v-if="dark"/><Moon v-else /></button>
        <button :title="t('work.settings')" @click="settings=true"><Settings2 /></button>
      </div>
    </header>
    <aside>
      <fieldset :disabled="locked">
        <legend><Server />{{ t('work.target') }}</legend>
        <HostConfig />
      </fieldset>
      <fieldset :disabled="locked">
        <legend><SlidersHorizontal />{{ t('sidebar.options') }}</legend>
        <SidebarOptions v-model="options" />
      </fieldset>
    </aside>
    <main>
      <section v-show="tab==='images'" class="queue">
        <ImageInput ref="imageInput" />
        <ImageTable :can-refresh="!!hosts.currentHost && !locked" @refresh="refreshRemote" @sample="imageInput?.previewExample(sampleList)" />
      </section>
      <section v-if="tab==='tasks'" class="scrollview">
        <div class="queue-head flex-wrap">
          <h1>{{ t('progress.title') }}</h1>
          <template v-if="!tasks.isRunning && tasks.taskStatus && (tasks.taskStatus.failedImages || tasks.taskStatus.cancelledImages)">
            <button class="action" :disabled="pending" :title="t('work.copyUnfinishedHint')" @click="useUnfinished('copy')">
              <Copy />{{ t('work.copyUnfinished') }}
            </button>
            <button class="action" :disabled="pending" @click="useUnfinished('select')">{{ t('work.retry') }}</button>
          </template>
        </div>
        <ProgressPanel />
      </section>
      <section v-if="tab==='history'" class="scrollview">
        <h1>{{ t('history.title') }}</h1>
        <HistoryView />
      </section>
    </main>
    <footer class="runbar">
      <template v-if="tasks.isRunning">
        <button class="runstate" @click="tab='tasks'"><Activity />
          {{ stopping ? t('work.stopping') : paused ? t('work.paused') : t('progress.title') }}
          <strong v-if="tasks.stream">{{ tasks.settled }} / {{ tasks.taskStatus?.totalImages }}</strong>
          <strong v-else>{{ Math.floor(tasks.overallProgress) }}%</strong>
        </button>
        <button class="action" :disabled="pending || stopping" @click="run('pause')">
          <Play v-if="paused" /><Pause v-else />{{ t(paused ? 'work.resume' : 'work.pause') }}
        </button>
        <button class="action danger" :disabled="pending || stopping" @click="run('stop')"><Square />{{ t('images.stop') }}</button>
      </template>
      <template v-else>
        <button class="selection" :title="t('review.open')" :disabled="!canStart" @click="reviewing=true"><CheckCheck />{{ t('sidebar.selected') }} <b>{{ selected.length }}</b> / {{ images.images.length }}
          <span v-if="size">{{ formatBytes(size) }}{{ selected.some(i=>!i.size) ? ' +' : '' }}</span>
          <ChevronUp v-if="canStart"/>
        </button>
        <span v-if="tooMany" class="hint text-destructive" role="alert">{{ t('review.limit') }}</span>
        <span v-else-if="!hosts.currentHost || !validPath" class="hint">{{ t(!hosts.currentHost ? 'toast.selectHost' : 'work.path') }}</span>
        <button class="action primary" :disabled="!canStart" @click="requestStart">{{ t('images.startTransfer') }}<ArrowRight /></button>
      </template>
    </footer>
    <TransferReview v-if="reviewing && hosts.currentHost && canStart" :host="hosts.currentHost" :options="options" :previous="previous"
      @cancel="reviewing=false" @confirm="run('start')" />
    <LogWindow v-model:visible="logs" />
    <SettingsDialog v-model:open="settings" />
  </div>
</template>
