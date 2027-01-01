import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import type { models } from '../../wailsjs/go/models'
import { maxBatchImages, maxManifestBytes } from '../utils/manifest'
import { ClipboardSetText } from '../../wailsjs/runtime/runtime'
import { ListRemoteTags } from '../../wailsjs/go/main/App'

type ResultRow = Pick<models.ImageTask, 'status' | 'imageName' | 'imageTag'>

function unfinished(tasks: ResultRow[]) {
  return tasks.filter(task => task.status === 'failed' || task.status === 'cancelled')
}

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
  let remoteTags: Set<string> | undefined
  const checkingRemote = ref(false)

  const selectedImages = computed(() => images.value.filter((i) => i.selected))

  const query = ref('')
  const filter = ref<'all' | 'selected' | 'local' | 'missing' | 'existing'>('all')
  const filteredImages = computed(() => {
    const text = query.value.trim().toLowerCase()
    if (!text && filter.value === 'all') return images.value
    return images.value.filter(img => {
      if (text && !img.fullName.toLowerCase().includes(text)) return false
      switch (filter.value) {
        case 'selected': return img.selected
        case 'local': return img.localExists
        case 'missing': return img.remoteExists === false
        case 'existing': return img.remoteExists === true
        default: return true
      }
    })
  })

  const hiddenSelected = computed(() => {
    if (filteredImages.value.length === images.value.length) return 0
    const visible = filteredImages.value.reduce((n, image) => n + Number(image.selected), 0)
    return selectedImages.value.length - visible
  })

  function clearHiddenSelection() {
    const visible = new Set(filteredImages.value)
    for (const item of selectedImages.value) {
      if (!visible.has(item)) item.selected = false
    }
  }

  function setFilteredSelection(selected: boolean) {
    for (const item of filteredImages.value) item.selected = selected
  }

  function resetFilter() {
    query.value = ''
    filter.value = 'all'
  }

  function addImage(name: string, tag: string, size?: number, localExists = false) {
    const fullName = `${name}:${tag}`
    if (images.value.some((i) => i.fullName === fullName)) return
    images.value.push({ name, tag, fullName, size, localExists, selected:true, remoteExists:remoteTags?.has(fullName) })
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

  function manifestSummary(manifest: models.Manifest) {
    const seen = new Set(images.value.map(img => img.fullName))
    const additions = (manifest.images ?? []).filter(({ name, tag }) => {
      const fullName = `${name}:${tag}`
      if (seen.has(fullName)) return false
      seen.add(fullName)
      return true
    })
    return { additions, existing: (manifest.images?.length ?? 0) - additions.length }
  }

  function batchImport(manifest: models.Manifest) {
    if (manifest.issues?.length) return 0
    // Local discovery can finish between preview and confirmation.
    const { additions } = manifestSummary(manifest)
    for (const { name, tag } of additions) {
      const fullName = `${name}:${tag}`
      images.value.push({ name, tag, fullName, localExists:false, selected:true, remoteExists:remoteTags?.has(fullName) })
    }
    if (additions.length) resetFilter()
    return additions.length
  }

  function copySelected() {
    return copyNames(selectedImages.value.map(image => image.fullName))
  }

  function copyUnfinished(tasks: ResultRow[]) {
    const names = unfinished(tasks).map(row => row.imageName + ':' + row.imageTag)
    return copyNames([...new Set(names)])
  }

  async function copyNames(names: string[]) {
    if (!names.length) return { count:0, needsSplit:false }
    const text = names.join('\n') + '\n'
    if (!await ClipboardSetText(text)) throw new Error('Clipboard unavailable')
    // Adding default tags may push even one valid input beyond the CLI byte limit.
    const needsSplit = names.length > maxBatchImages || new TextEncoder().encode(text).length > maxManifestBytes
    return { count:names.length, needsSplit }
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
      images.value.push({ fullName, name:row.name, tag:row.tag, size:row.size, localExists:true, selected:false, remoteExists:remoteTags?.has(fullName) })
    }
  }

  const remoteError = ref('')
  function selectUnfinished(tasks: ResultRow[], expected = 1) {
    const retryable = unfinished(tasks)
    if (!retryable.length || retryable.length < expected) return false
    resetFilter()
    const index = new Map(images.value.map(item => [item.fullName, item]))
    deselectAll()
    for (const task of retryable) {
      const name = task.imageName
      const tag = task.imageTag
      const fullName = name + ':' + tag
      const item = index.get(fullName)
      if (item) item.selected = true
      else {
        const added = { name, tag, fullName, localExists:false, selected:true, remoteExists:remoteTags?.has(fullName) }
        images.value.push(added)
        index.set(fullName, added)
      }
    }
    return true
  }

  let remoteRequest = 0

  async function checkRemoteStatus(hostId: string, allowSudo = false) {
    remoteError.value = ''
    remoteTags = undefined
    checkingRemote.value = !!hostId && images.value.length > 0
    const request = ++remoteRequest
    for (const img of images.value) img.remoteExists = undefined
    if (!hostId || images.value.length === 0) return
    try {
      const remote = await ListRemoteTags(hostId, allowSudo)
      if (request !== remoteRequest) return
      remoteTags = new Set(remote ?? [])
      for (const img of images.value) img.remoteExists = remoteTags.has(img.fullName)
    } catch (e) {
      if (request === remoteRequest) remoteError.value = String(e)
    } finally {
      if (request === remoteRequest) checkingRemote.value = false
    }
  }

  return {
    images,
    query,
    filter,
    filteredImages,
    hiddenSelected,
    clearHiddenSelection,
    resetFilter,
    setFilteredSelection,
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
    manifestSummary,
    copySelected,
    copyUnfinished,
    setRemoteExists,
    selectUnfinished,
    checkRemoteStatus,
    remoteError,
    checkingRemote,
  }
})
