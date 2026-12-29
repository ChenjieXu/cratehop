<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Box, X, CircleCheck, CircleDashed, CircleMinus, RefreshCw, FileSearch, ArrowRight } from 'lucide-vue-next'
import { configErrorText } from '@/stores/host'
import { useImageStore } from '@/stores/image'
import { formatBytes } from '@/utils/format'
import ListToolbar from './ListToolbar.vue'
import Checkbox from './ui/Checkbox.vue'
defineProps<{canRefresh?:boolean}>()
defineEmits<{refresh:[],sample:[]}>()
const images = useImageStore()
const { t } = useI18n()
const pageSize = 50
const page = ref(1)
const inventory = ref<HTMLElement>()
const rows = computed(() => images.filteredImages.slice((page.value-1)*pageSize, page.value*pageSize))
const selected = computed(() => images.selectedImages.length - images.hiddenSelected)
const all = computed(() => selected.value > 0 && selected.value === images.filteredImages.length)
watch([page, () => images.query, () => images.filter], () => inventory.value?.scrollTo(0, 0))
watch(() => images.images.length, n => {
  if (!n) { page.value = 1; images.resetFilter() }
})
</script>
<template>
  <ListToolbar v-if="images.images.length" v-model:query="images.query" v-model:filter="images.filter"
    v-model:page="page" :count="images.filteredImages.length" :page-size="pageSize"
    :filters="['all', 'selected', 'local', 'missing', 'existing']" />
  <div v-if="images.hiddenSelected" class="flex items-center gap-3 -my-1 text-xs text-muted-foreground">
    {{ t('filters.hidden',{ n:images.hiddenSelected }) }}
    <button class="text-primary font-medium hover:underline" @click="images.clearHiddenSelection">{{ t('filters.clearHidden') }}</button>
  </div>
  <div ref="inventory" class="inventory">
    <details v-if="images.remoteError" class="warning-msg">
      <summary>{{ t('work.previewError') }}</summary>{{ configErrorText(images.remoteError, t) }}
    </details>
    <table v-if="images.images.length">
      <thead><tr>
        <th><Checkbox :checked="all" :mixed="!all && selected>0" :aria-label="t(all ? 'filters.deselect' : 'filters.select')" :title="t(all ? 'filters.deselect' : 'filters.select')" :disabled="!rows.length" @update:checked="images.setFilteredSelection" /></th>
        <th>{{ t('images.image') }}</th><th>{{ t('images.size') }}</th>
        <th>{{ t('images.local') }}</th><th><button class="refresh" :title="t('work.refreshRemote')" :aria-label="t('work.refreshRemote')"
            :disabled="!canRefresh || images.checkingRemote || !images.images.length" @click="$emit('refresh')">
            {{ t('images.remote') }}<RefreshCw v-if="images.images.length && canRefresh" :class="{'animate-spin':images.checkingRemote}"/>
          </button></th><th></th>
      </tr></thead>
      <tbody>
        <tr v-for="image in rows" :key="image.fullName" :class="{selected:image.selected}" @click="image.selected = !image.selected">
          <td><Checkbox :checked="image.selected" :aria-label="image.fullName" @update:checked="image.selected = $event" /></td>
          <td><div class="repo"><Box /><b :title="image.fullName">{{ image.name }}</b><code>{{ image.tag }}</code></div></td>
          <td class="bytes">{{ image.size ? formatBytes(image.size) : '—' }}</td>
          <td><span class="state" :class="{yes:image.localExists}">
            <CircleCheck v-if="image.localExists"/><CircleDashed v-else/>
            {{ t(image.localExists?'images.pulled':'images.pending') }}</span></td>
          <td><span class="state" :class="{yes:image.remoteExists}">
            <CircleCheck v-if="image.remoteExists"/><CircleMinus v-else-if="image.remoteExists===false"/><CircleDashed v-else/>
            {{ t(image.remoteExists?'images.exists':image.remoteExists===false?'images.notFound':'images.unknown') }}</span></td>
          <td><button class="remove" :title="t('work.remove')" @click.stop="images.removeImage(images.images.indexOf(image))"><X /></button></td>
        </tr>
      </tbody>
    </table>
    <div v-if="!images.images.length" class="welcome">
      <img src="../assets/route.svg" alt="" />
      <h2>{{ t('welcome.title') }}</h2>
      <p>{{ t('welcome.hint') }}</p>
      <button class="action" @click="$emit('sample')">
        <FileSearch />{{ t('welcome.preview') }}<ArrowRight />
      </button>
    </div>
    <div v-else-if="!images.filteredImages.length" class="empty">
      <p>{{ t('filters.none') }}</p>
      <button class="action mx-auto" @click="images.resetFilter">{{ t('filters.reset') }}</button>
    </div>
  </div>
</template>

<style scoped>
.welcome {display:flex;flex-direction:column;align-items:center;margin:auto;padding:22px;text-align:center}
.welcome img {width:clamp(200px,35vh,310px);margin-bottom:22px}
.welcome h2 {font-size:21px;font-weight:650;letter-spacing:-.45px}
.welcome p {font-size:13px;color:var(--color-muted-foreground);max-width:420px;margin:9px auto 20px}
.welcome .action {height:39px;background:var(--tint);border-color:transparent;color:var(--color-primary);font-weight:600}
.welcome .action:hover {border-color:var(--focus)}
@media(max-height:680px){.welcome img{width:184px;margin-bottom:10px}.welcome h2{font-size:18px}}
</style>
