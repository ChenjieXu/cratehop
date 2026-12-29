<script setup lang="ts">
import { ref, watch, nextTick, onBeforeUnmount } from 'vue'
import { X } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const props = defineProps<{ open?:boolean, title?:string, class?:string }>()
const emit = defineEmits<{ 'update:open':[value:boolean] }>()
const dialog = ref<HTMLDialogElement>()
// Conditional dialogs must close before removal for native focus restoration.
onBeforeUnmount(() => dialog.value?.close())
watch(() => props.open, async open => {
  await nextTick()
  if (open) dialog.value?.showModal()
  else dialog.value?.close()
}, { immediate:true })
</script>

<template>
  <Teleport to="body">
    <dialog ref="dialog" :aria-label="title" :class="cn('modal',props.class)"
      @cancel.prevent="emit('update:open',false)" @click.self="emit('update:open',false)">
      <div v-if="open" class="p-6">
        <div class="mb-5 flex items-center justify-between">
          <h2 class="text-lg font-semibold">{{ title }}</h2>
          <button class="remove" aria-label="Close" @click="emit('update:open',false)"><X :size="18" /></button>
        </div>
        <div class="text-sm text-muted-foreground"><slot /></div>
        <div v-if="$slots.footer" class="mt-5 flex justify-end gap-2"><slot name="footer" /></div>
      </div>
    </dialog>
  </Teleport>
</template>
<style>
.modal {margin:auto;width:min(92vw,520px);max-height:90vh;overflow:auto;color:var(--color-foreground);background:var(--color-background);border-radius:16px;box-shadow:0 20px 80px #10193536}
.modal::backdrop {background:#0b163963;backdrop-filter:blur(3px)}
.modal svg,.inventory [role=checkbox] svg {width:15px;height:15px}
.warning-msg {padding:10px 16px;color:var(--color-destructive);overflow-wrap:anywhere}
.warning-msg summary {cursor:pointer}
</style>
