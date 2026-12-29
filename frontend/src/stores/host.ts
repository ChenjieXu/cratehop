import { defineStore } from 'pinia'
import { ref, computed, watch, type Ref } from 'vue'
import { models } from '../../wailsjs/go/models'
import {
  GetHosts,
  ProbeEndpoint,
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

  const loadFailed = ref(false)
  let reload = 0
  async function fetchHosts() {
    const request = ++reload
    try {
      const result = await GetHosts()
      if (request !== reload) return
      hosts.value = result || []
      loadFailed.value = false
    } catch {
      if (request !== reload) return
      loadFailed.value = true
      hosts.value = []
    }
    // A saved host can change endpoint or credentials without changing its id.
    selectHost(currentHost.value?.id ?? hosts.value.find(h => h.isDefault)?.id ?? hosts.value[0]?.id ?? '')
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
    reload++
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
    connectionMessage.value = ''
    connectionStatus.value = ''
    connectionError.value = ''
  }

  return {
    hosts,
    currentHostId,
    loadFailed,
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

// HTML patterns use Unicode sets. A literal slash must be escaped inside a set.
export const fingerprintPattern = String.raw`SHA256:[A-Za-z0-9+\x2F]{43}`
const validFingerprint = new RegExp('^' + fingerprintPattern + '$')

// Each editor owns its preview. Never store unverified keys in the host list.
export function useEndpointProbe(form: Ref<models.Host>) {
  const busy = ref(false)
  const observed = ref('')
  const confirmed = ref(false)
  const error = ref('')
  const canProbe = computed(() => {
    const { host, port } = form.value
    return !!host && !/\s/.test(host) && Number.isInteger(port) && port > 0 && port <= 65535
  })
  let revision = 0

  function discard() {
    revision++
    busy.value = confirmed.value = false
    error.value = observed.value = ''
  }

  watch([form, () => form.value.host, () => form.value.port], ([next], [prev]) => {
    discard()
    if (next === prev) next.hostKeyFingerprint = ''
  }, {flush:'sync'})

  async function probe() {
    if (!canProbe.value || busy.value) return
    discard()
    const request = revision
    busy.value = true
    try {
      const key = await ProbeEndpoint(form.value.host, form.value.port)
      if (request !== revision) return
      if (validFingerprint.test(key)) observed.value = key
      else error.value = 'invalid'
    } catch (err) {
      if (request === revision) error.value = String(err)
    } finally {
      if (request === revision) busy.value = false
    }
  }

  function apply() {
    if (!confirmed.value || !observed.value) return
    form.value.hostKeyFingerprint = observed.value
    discard()
  }

  return { busy, observed, confirmed, error, canProbe, probe, discard, apply }
}
