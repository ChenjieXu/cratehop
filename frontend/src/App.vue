<script setup lang="ts">
import { onMounted } from 'vue'
import MainView from './views/MainView.vue'
import Toaster from '@/components/ui/Toaster.vue'
import { useHostStore } from './stores/host'
import { useTaskStore } from './stores/task'

const hostStore = useHostStore()
const taskStore = useTaskStore()

onMounted(() => {
  taskStore.initEventListeners()
  hostStore.fetchHosts()
})
</script>

<template>
  <div class="h-screen bg-background text-foreground">
    <MainView />
    <Toaster />
  </div>
</template>
