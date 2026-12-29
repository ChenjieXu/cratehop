<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Box, X, CircleCheck, CircleDashed, CircleMinus } from 'lucide-vue-next'
import { useImageStore } from '@/stores/image'
import { formatBytes } from '@/utils/format'
import Checkbox from './ui/Checkbox.vue'
const images = useImageStore()
const { t } = useI18n()
const all = computed(() => images.images.length>0 && images.selectedImages.length===images.images.length)
</script>
<template>
  <div class="inventory">
    <details v-if="images.remoteError" class="warning-msg">
      <summary>{{ t('work.previewError') }}</summary>{{ images.remoteError }}
    </details>
    <table>
      <thead><tr>
        <th><Checkbox :checked="all" :aria-label="t('images.selectAll')" :disabled="!images.images.length" @update:checked="all ? images.deselectAll() : images.selectAll()" /></th>
        <th>{{ t('images.image') }}</th><th>{{ t('images.size') }}</th>
        <th>{{ t('images.local') }}</th><th>{{ t('images.remote') }}</th><th></th>
      </tr></thead>
      <tbody>
        <tr v-for="(image,index) in images.images" :key="image.fullName" :class="{selected:image.selected}" @click="images.toggleSelect(index)">
          <td><Checkbox :checked="image.selected" :aria-label="image.fullName" @update:checked="images.toggleSelect(index)" /></td>
          <td><div class="repo"><Box /><b :title="image.fullName">{{ image.name }}</b><code>{{ image.tag }}</code></div></td>
          <td class="bytes">{{ image.size ? formatBytes(image.size) : '—' }}</td>
          <td><span class="state" :class="{yes:image.localExists}">
            <CircleCheck v-if="image.localExists"/><CircleDashed v-else/>
            {{ t(image.localExists?'images.pulled':'images.pending') }}</span></td>
          <td><span class="state" :class="{yes:image.remoteExists}">
            <CircleCheck v-if="image.remoteExists"/><CircleMinus v-else-if="image.remoteExists===false"/><CircleDashed v-else/>
            {{ t(image.remoteExists?'images.exists':image.remoteExists===false?'images.notFound':'images.unknown') }}</span></td>
          <td><button class="remove" :title="t('work.remove')" @click.stop="images.removeImage(index)"><X /></button></td>
        </tr>
      </tbody>
    </table>
    <div v-if="!images.images.length" class="empty">
      <img src="../assets/route.svg" alt="" />
      <h2>{{ t('images.noImages') }}</h2>
      <p>{{ t('work.empty') }}</p>
    </div>
  </div>
</template>
