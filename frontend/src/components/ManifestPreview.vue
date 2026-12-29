<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Box, ChevronLeft, ChevronRight, FileText, TriangleAlert } from 'lucide-vue-next'
import type { models } from '../../wailsjs/go/models'
import { useImageStore } from '@/stores/image'
import Dialog from './ui/Dialog.vue'

const props = defineProps<{ name:string, manifest:models.Manifest }>()
const emit = defineEmits<{ cancel:[], confirm:[] }>()
const { t } = useI18n()
const images = useImageStore()
const summary = computed(() => images.manifestSummary(props.manifest))
const issues = computed(() => props.manifest.issues ?? [])
const count = computed(() => issues.value.length ? 0 : summary.value.additions.length)
const page = ref(1)
const pageSize = 8
const pages = computed(() => Math.ceil((issues.value.length || count.value) / pageSize))
const current = computed(() => Math.min(page.value, pages.value || 1))
const offset = computed(() => (current.value - 1) * pageSize)
</script>

<template>
  <Dialog open :title="t('manifest.preview')" @update:open="emit('cancel')">
    <div class="file"><FileText/><strong :title="name">{{ name }}</strong></div>
    <dl>
      <div><dt>{{ t('manifest.new') }}</dt><dd>{{ count }}</dd></div>
      <div><dt>{{ t('manifest.duplicates') }}</dt><dd>{{ manifest.duplicates }}</dd></div>
      <div><dt>{{ t('manifest.existing') }}</dt><dd>{{ summary.existing }}</dd></div>
      <div :class="{invalid:issues.length}"><dt>{{ t('manifest.errors') }}</dt><dd>{{ issues.length }}</dd></div>
    </dl>
    <p v-if="issues.length" class="invalid" role="alert">{{ t('manifest.blocked') }}</p>
    <p v-else-if="!count">{{ t(manifest.images?.length ? 'manifest.already' : 'manifest.empty') }}</p>
    <p v-else>{{ t('manifest.selection') }}</p>
    <ul v-if="issues.length" class="problems">
      <li v-for="issue in issues.slice(offset, offset+pageSize)" :key="issue.line">
        <TriangleAlert/><b>{{ t('manifest.line', {n:issue.line}) }}</b>{{ t('manifest.'+issue.code) }}
      </li>
    </ul>
    <ul v-else-if="count" class="references">
      <li v-for="image in summary.additions.slice(offset, offset+pageSize)" :key="image.name+':'+image.tag">
        <Box/><code>{{ image.name }}:{{ image.tag }}</code>
      </li>
    </ul>
    <div v-if="pages>1" class="pager">
      <button :aria-label="t('filters.previous')" :disabled="current<=1" @click="page=current-1"><ChevronLeft/></button>
      <span aria-live="polite">{{ current }} / {{ pages }}</span>
      <button :aria-label="t('filters.next')" :disabled="current>=pages" @click="page=current+1"><ChevronRight/></button>
    </div>
    <p class="format">{{ t('manifest.format') }}</p>
    <template #footer>
      <div class="buttons">
        <button class="action" @click="emit('cancel')">{{ t('work.cancel') }}</button>
        <button class="action primary" :disabled="!count" @click="emit('confirm')">
          {{ count ? t('manifest.confirm', {n:count}) : t('work.import') }}<ArrowRight/>
        </button>
      </div>
    </template>
  </Dialog>
</template>

<style scoped>
.file,.buttons,li,.pager {display:flex;align-items:center;gap:9px}
.file {color:var(--color-foreground)}
.file strong {font-weight:550;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.file svg,.references svg,dl div:first-child dd {color:var(--color-primary)}
dl {display:grid;grid-template-columns:repeat(4,1fr);padding:13px 0;margin:14px 0;background:var(--soft);border:1px solid var(--color-border);border-radius:10px;text-align:center}
dl div+div {border-left:1px solid var(--color-border)}
dt,.format,.pager {font-size:12px}
dd {font-size:21px;font-weight:650;color:var(--color-foreground)}
dd,.pager {font-variant-numeric:tabular-nums}
.invalid,.invalid dd,.problems svg {color:#b83843}
.dark .invalid,.dark .invalid dd,.dark .problems svg {color:#ff9da5}
ul {margin-top:12px;max-height:33vh;overflow:auto;border:1px solid var(--color-border);border-radius:9px}
li {padding:8px 11px;color:var(--color-foreground);font-size:12px;overflow-wrap:anywhere}
li+li {border-top:1px solid var(--color-border)}
li svg,li b {flex-shrink:0}
li b {font-weight:600}
.pager {justify-content:center;margin-top:6px}
.pager button {display:grid;place-items:center;width:28px;height:28px;border-radius:6px}
.pager button:hover:not(:disabled) {background:var(--tint);color:var(--color-primary)}
.format {margin-top:12px}
.buttons {justify-content:flex-end}
</style>
