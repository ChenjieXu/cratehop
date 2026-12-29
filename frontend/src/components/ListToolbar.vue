<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight, Search } from 'lucide-vue-next'

const { t } = useI18n()
const props = defineProps<{ count:number, pageSize:number, filters:string[] }>()
const query = defineModel<string>('query', {required:true})
const filter = defineModel<string>('filter', {required:true})
const page = defineModel<number>('page', {required:true})
const pages = computed(() => Math.max(1, Math.ceil(props.count / props.pageSize)))
watch([query, filter], () => { page.value = 1 })
watch(pages, last => { if (page.value > last) page.value = last })
</script>

<template>
  <div class="list-tools">
    <label><Search /><input v-model="query" type="search" :placeholder="t('images.searchPlaceholder')" :aria-label="t('images.searchPlaceholder')" spellcheck="false"/></label>
    <select v-model="filter" :aria-label="t('filters.label')">
      <option v-for="key in filters" :key="key" :value="key">{{ t('filters.'+key) }}</option>
    </select>
    <span>{{ t('filters.count',{ n:count }) }}</span>
    <div v-if="pages>1" class="stepper">
      <button :disabled="page===1" :aria-label="t('filters.previous')" @click="page--"><ChevronLeft/></button>
      <span>{{ page }} / {{ pages }}</span>
      <button :disabled="page===pages" :aria-label="t('filters.next')" @click="page++"><ChevronRight/></button>
    </div>
  </div>
</template>

<style scoped>
.list-tools, label {display:flex;align-items:center;gap:9px;min-width:0}
.list-tools {color:var(--color-muted-foreground);font-size:12px;font-variant-numeric:tabular-nums;white-space:nowrap}
label,select,.stepper {border-radius:8px;border:1px solid var(--color-border);background:var(--color-background);height:34px}
label {flex:1;padding:0 10px}
label:focus-within {border-color:var(--focus)}
label svg {width:15px}
input {flex:1;min-width:0;outline:none}
input,select {color:var(--color-foreground)}
select {padding:0 8px;max-width:165px}
.stepper span {padding:0 4px}
</style>
