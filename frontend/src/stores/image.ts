import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { parseImageName } from '../utils/format'
import { ListRemoteTags } from '../../wailsjs/go/main/App'

export interface ImageItem {
  name: string
  tag: string
  fullName: string
  size?: number
  localExists: boolean
  remoteExists?: boolean
  selected: boolean
}

export const useImageStore = defineStore('image', () => {
  const images = ref<ImageItem[]>([])

  const selectedImages = computed(() => images.value.filter((i) => i.selected))

  function addImage(name: string, tag: string, size?: number, localExists = false) {
    const fullName = `${name}:${tag}`
    if (images.value.some((i) => i.fullName === fullName)) return
    images.value.push({ name, tag, fullName, size, localExists, selected: true })
  }

  function removeImage(index: number) {
    images.value.splice(index, 1)
  }

  function clearAll() {
    images.value = []
  }

  function toggleSelect(index: number) {
    if (index >= 0 && index < images.value.length) {
      images.value[index].selected = !images.value[index].selected
    }
  }

  function selectAll() {
    images.value.forEach((img) => (img.selected = true))
  }

  function deselectAll() {
    images.value.forEach((img) => (img.selected = false))
  }

  function batchImport(text: string) {
    const seen = new Set(images.value.map(img => img.fullName))
    for (const line of text.split('\n')) {
      if (!line.trim()) continue
      const { name, tag } = parseImageName(line.trim())
      const fullName = `${name}:${tag}`
      if (seen.has(fullName)) continue
      seen.add(fullName)
      images.value.push({ name, tag, fullName, localExists: false, selected: true })
    }
  }

  function setRemoteExists(fullName: string, exists: boolean) {
    const img = images.value.find((i) => i.fullName === fullName)
    if (img) {
      img.remoteExists = exists
    }
  }

  function replaceWithLocal(localImages: any[]) {
    images.value = localImages
      .filter((img) => img.name)
      .map((img) => ({
        name: img.name,
        tag: img.tag || 'latest',
        fullName: `${img.name}:${img.tag || 'latest'}`,
        size: img.size || undefined,
        localExists: true,
        selected: false,
      }))
  }

  function mergeLocal(rows: { name:string, tag:string, size:number }[]) {
    const inventory = new Map(rows.map(row => [row.name + ':' + row.tag, row]))
    for (const item of images.value) {
      const row = inventory.get(item.fullName)
      item.localExists = !!row
      item.size = row?.size
      inventory.delete(item.fullName)
    }
    for (const [fullName, row] of inventory) {
      images.value.push({ fullName, name:row.name, tag:row.tag, size:row.size, localExists:true, selected:false })
    }
  }

  const remoteError = ref('')
  function selectUnfinished(tasks: {status:string, imageName:string, imageTag:string}[]) {
    const index = new Map(images.value.map(item => [item.fullName, item]))
    deselectAll()
    for (const task of tasks) {
      if (task.status !== 'failed' && task.status !== 'cancelled') continue
      const name = task.imageName
      const tag = task.imageTag
      const fullName = name + ':' + tag
      const item = index.get(fullName)
      if (item) item.selected = true
      else {
        const added = { name, tag, fullName, localExists:false, selected:true }
        images.value.push(added)
        index.set(fullName, added)
      }
    }
  }

  let remoteRequest = 0

  async function checkRemoteStatus(hostId: string, allowSudo = false) {
    remoteError.value = ''
    const request = ++remoteRequest
    for (const img of images.value) img.remoteExists = undefined
    if (!hostId || images.value.length === 0) return
    try {
      const remote = await ListRemoteTags(hostId, allowSudo)
      if (request !== remoteRequest) return
      const names = new Set(remote ?? [])
      for (const img of images.value) img.remoteExists = names.has(img.fullName)
    } catch (e) {
      if (request === remoteRequest) remoteError.value = String(e)
    }
  }

  return {
    images,
    selectedImages,
    addImage,
    removeImage,
    clearAll,
    toggleSelect,
    selectAll,
    deselectAll,
    replaceWithLocal,
    mergeLocal,
    batchImport,
    setRemoteExists,
    selectUnfinished,
    checkRemoteStatus,
    remoteError,
  }
})
