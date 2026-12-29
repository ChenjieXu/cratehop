<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { History, Server, Clock3 } from 'lucide-vue-next'
import { useTaskStore } from '@/stores/task'

const { t } = useI18n()
const store = useTaskStore()
</script>

<template>
  <template v-if="store.history.length">
    <p class="caption">{{ t('history.session') }}</p>
    <ol>
      <li v-for="item in store.history" :key="item.id">
        <div class="headline">
          <Server/><strong :title="item.host">{{ item.host || t('work.target') }}</strong>
          <time>{{ item.time }}</time>
          <span :class="item.status">{{ t('history.'+item.status) }}</span>
        </div>
        <div class="results">
          <span>{{ t('progress.total') }} <b>{{ item.total }}</b></span>
          <span class="success">{{ t('progress.completed') }} <b>{{ item.completed }}</b></span>
          <span v-if="item.skipped">{{ t('progress.skipped') }} <b>{{ item.skipped }}</b></span>
          <span v-if="item.failed" class="failed">{{ t('progress.failed') }} <b>{{ item.failed }}</b></span>
          <span v-if="item.cancelled">{{ t('progress.cancelled') }} <b>{{ item.cancelled }}</b></span>
          <span class="duration" :title="t('history.duration')"><Clock3/>{{ item.duration }}</span>
        </div>
      </li>
    </ol>
  </template>
  <div v-else class="empty"><History class="mx-auto text-primary"/><p>{{ t('history.noHistory') }}</p></div>
</template>

<style scoped>
.caption,ol {color:var(--color-muted-foreground);font-size:12px;font-variant-numeric:tabular-nums}
.caption {margin-top:-10px}
ol {background:var(--color-background);border-radius:11px;border:1px solid var(--color-border)}
li {padding:16px 18px}
li+li {border-top:1px solid var(--color-border)}
.headline,.results,.duration {display:flex;gap:10px;align-items:center;white-space:nowrap}
.headline strong {overflow:hidden;text-overflow:ellipsis;color:var(--color-foreground);font-size:14px}
.headline span {margin-left:auto;padding:2px 9px;border-radius:6px;background:color-mix(in srgb,currentColor 8%,transparent);font-weight:560}
.results {gap:14px;margin:9px 0 0 27px;flex-wrap:wrap}
.duration {margin-left:auto;gap:5px}
.duration svg {width:14px}
.success {color:var(--color-success)}
.failed,.partial {color:#b83843}
.dark .failed,.dark .partial {color:#ff9da5}
</style>
