<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Box, ChevronLeft, ChevronRight, Server, TriangleAlert } from 'lucide-vue-next'
import type { models } from '../../wailsjs/go/models'
import { useImageStore } from '@/stores/image'
import Dialog from './ui/Dialog.vue'

const props = defineProps<{ host:models.Host, previous?:models.Host, options:models.TransferOptions }>()
const emit = defineEmits<{ cancel:[], confirm:[] }>()
const { t } = useI18n()
const images = useImageStore()
const selected = computed(() => images.selectedImages)
const visible = computed(() => images.hiddenSelected ? new Set(images.filteredImages) : null)
const present = computed(() => props.options.skipExisting ? 'skip' : 'replace')
const summary = computed(() => {
  const counts = { missing:0, present:0, unknown:0 }
  for (const item of selected.value) {
    if (item.remoteExists === undefined) counts.unknown++
    else if (item.remoteExists) counts.present++
    else counts.missing++
  }
  return counts
})
const page = ref(1)
const pageSize = 5
const pages = computed(() => Math.ceil(selected.value.length / pageSize))
const rows = computed(() => selected.value.slice((page.value-1)*pageSize, page.value*pageSize))
watch(pages, n => { if (page.value > n) page.value = Math.max(n,1) })
function clearHidden() {
  images.clearHiddenSelection()
  if (!selected.value.length) emit('cancel')
}
</script>

<template>
  <Dialog open :title="t('review.title')" @update:open="emit('cancel')">
    <div class="batch-review">
      <div class="endpoint">
        <Server/><div><strong>{{ host.name }}</strong><small>{{ host.user }}@{{ host.host }} · {{ host.port }}</small></div>
        <span>{{ t(options.stream ? 'work.stream' : 'work.archive') }}</span>
      </div>
      <div v-if="previous" class="redirect" role="alert">
        <TriangleAlert/>
        <div>{{ t('review.redirect') }}<small>{{ t('review.previous') }} · {{ previous.name }} · {{ previous.user }}@{{ previous.host }}:{{ previous.port }}</small></div>
      </div>
      <dl>
        <div><dt>{{ t('review.missing') }}</dt><dd>{{ summary.missing }}</dd></div>
        <div :class="{risk:summary.present && !options.skipExisting}"><dt>{{ t('review.'+present) }}</dt><dd>{{ summary.present }}</dd></div>
        <div><dt>{{ t('review.unknown') }}</dt><dd>{{ summary.unknown }}</dd></div>
      </dl>
      <div v-if="images.hiddenSelected" class="hidden-note">
        <span>{{ t('review.hidden', {n:images.hiddenSelected}) }}</span>
        <button class="clear-hidden" @click="clearHidden">{{ t('filters.clearHidden') }}</button>
      </div>
      <ul>
        <li v-for="image in rows" :key="image.fullName">
          <Box/><code :title="image.fullName">{{ image.fullName }}</code>
          <small v-if="visible && !visible.has(image)">{{ t('review.outside') }}</small>
          <span :class="{risk:image.remoteExists && !options.skipExisting}">
            {{ t('review.'+(image.remoteExists === undefined ? 'unknown' : image.remoteExists ? present : 'missing')) }}
          </span>
        </li>
      </ul>
      <div v-if="pages>1" class="paging">
        <button :aria-label="t('filters.previous')" :disabled="page===1" @click="page--"><ChevronLeft/></button>
        {{ page }} / {{ pages }}
        <button :aria-label="t('filters.next')" :disabled="page===pages" @click="page++"><ChevronRight/></button>
      </div>
      <p :class="{risk:!options.skipExisting}">
        <TriangleAlert v-if="!options.skipExisting"/>
        {{ t(options.skipExisting ? 'review.checked' : 'review.overwrite') }}
      </p>
    </div>
    <template #footer>
      <button class="action" @click="emit('cancel')">{{ t('work.cancel') }}</button>
      <button class="action primary" :disabled="!selected.length" @click="emit('confirm')">
        {{ t('review.confirm', {n:selected.length}) }}<ArrowRight/>
      </button>
    </template>
  </Dialog>
</template>

<style scoped>
.batch-review {font-size:13px;font-variant-numeric:tabular-nums}
.redirect {display:flex;gap:9px;margin-top:14px;padding:11px;border-radius:8px;background:color-mix(in srgb,var(--color-destructive) 7%,transparent);color:var(--color-destructive)}
.redirect small {display:block;margin-top:4px;color:var(--color-foreground);overflow-wrap:anywhere}
.redirect svg {margin-top:2px}
.endpoint,li,.paging,p,.hidden-note {display:flex;align-items:center;gap:9px}
.endpoint svg,li svg {color:var(--color-primary)}
svg,.endpoint span,li span,li small {flex:none}
.endpoint div,li code {min-width:0;flex:1}
strong,code,.endpoint small {display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
strong,code,dd {color:var(--color-foreground)}
.endpoint span,li small {padding:2px 7px;background:var(--tint);color:var(--color-primary);border-radius:5px;font-size:11px}
dl {display:grid;grid-template-columns:repeat(3,1fr);padding:13px 0;margin:16px 0 6px;border-radius:10px;border:1px solid var(--color-border);background:var(--soft)}
dl div {padding-left:15px}
dl div+div {border-left:1px solid var(--color-border)}
dt,li span,.paging,.endpoint small,p {font-size:12px}
dd {font-size:21px;font-weight:620}
.hidden-note {justify-content:space-between;background:var(--tint);padding:10px;border-radius:8px;margin-top:12px;font-size:12px}
.clear-hidden {color:var(--color-primary);font-weight:600}
li {min-height:38px;border-bottom:1px solid var(--color-border)}
.risk,.risk dd {color:var(--color-destructive)}
.paging {justify-content:flex-end;margin-top:6px}
.paging button {padding:6px}
p {align-items:flex-start;margin-top:12px;line-height:1.6}
p svg {margin-top:2px}
</style>
