import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { models } from '../../wailsjs/go/models'
import {
  GetHosts,
  AddHost,
  UpdateHost,
  DeleteHost,
  TestConnection,
} from '../../wailsjs/go/main/App'

export const useHostStore = defineStore('host', () => {
  const hosts = ref<models.Host[]>([])
  const currentHostId = ref<string>('')
  const connectionStatus = ref<string>('') // '', 'testing', 'success', 'failed'
  const connectionError = ref<string>('')

  const currentHost = computed(() =>
    hosts.value.find((h) => h.id === currentHostId.value)
  )

  async function fetchHosts() {
    const result = await GetHosts()
    hosts.value = result || []
    if (!currentHost.value) selectHost('')
    if (!currentHostId.value && hosts.value.length > 0) {
      const defaultHost = hosts.value.find((h) => h.isDefault)
      currentHostId.value = defaultHost?.id ?? hosts.value[0].id
    }
  }

  async function addHost(host: models.Host) {
    const created = await AddHost(host)
    await fetchHosts()
    selectHost(created.id)
    return created
  }

  async function updateHost(host: models.Host) {
    await UpdateHost(host)
    await fetchHosts()
    selectHost(host.id)
  }

  async function deleteHost(id: string) {
    await DeleteHost(id)
    hosts.value = hosts.value.filter((h) => h.id !== id)
    if (currentHostId.value === id) {
      selectHost(hosts.value[0]?.id ?? '')
    }
  }

  const connectionMessage = ref<string>('')

  let revision = 0
  async function testConnection() {
    if (!currentHostId.value) return
    const request = ++revision
    connectionStatus.value = 'testing'
    connectionError.value = ''
    connectionMessage.value = ''
    try {
      const msg = await TestConnection(currentHostId.value)
      if (request !== revision) return
      connectionStatus.value = 'success'
      connectionMessage.value = msg
    } catch (e: any) {
      if (request !== revision) return
      connectionStatus.value = 'failed'
      connectionError.value = e?.message || String(e)
    }
  }

  function selectHost(id: string) {
    revision++
    currentHostId.value = id
    connectionStatus.value = ''
    connectionError.value = ''
  }

  return {
    hosts,
    currentHostId,
    currentHost,
    connectionStatus,
    connectionError,
    connectionMessage,
    fetchHosts,
    addHost,
    updateHost,
    deleteHost,
    testConnection,
    selectHost,
  }
})
