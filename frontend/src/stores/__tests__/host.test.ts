import { createPinia, setActivePinia } from 'pinia'
import { it, expect, vi } from 'vitest'
import { ref } from 'vue'
import { models } from '../../../wailsjs/go/models'
import { TestConnection, GetHosts, ProbeEndpoint, UpdateHost, DeleteHost, AddHost } from '../../../wailsjs/go/main/App'
import { useHostStore, useEndpointProbe, fingerprintPattern, isStaleConfig, configErrorText } from '../host'

vi.mock('../../../wailsjs/go/main/App', () => ({
  TestConnection: vi.fn(), GetHosts: vi.fn(), ProbeEndpoint: vi.fn(),
  UpdateHost: vi.fn(), DeleteHost: vi.fn(), AddHost: vi.fn(),
}))

it('discards a connection result after a target switch', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  hosts.selectHost('a')
  vi.mocked(TestConnection).mockResolvedValue('SSH OK')
  const running = hosts.testConnection()
  hosts.selectHost('b')
  await running
  expect(hosts.connectionStatus).toBe('')
})

const endpoint = () => new models.Host({
  id:'a', host:'original.test', port:22, user:'alice', password:'example',
  keyPath:'example.key', hostKeyFingerprint:'',
})
const key = 'SHA256:' + 'A'.repeat(43)

it('invalidates connection state on reload even if the host id is unchanged', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  vi.mocked(GetHosts).mockResolvedValue([endpoint()])
  await hosts.fetchHosts()
  vi.mocked(TestConnection).mockResolvedValue('connected')
  await hosts.testConnection()
  vi.mocked(GetHosts).mockResolvedValue([{...endpoint(), port:2200}])
  await hosts.fetchHosts()
  expect(hosts.connectionMessage).toBe('')
  expect(hosts.connectionStatus).toBe('')
  hosts.selectHost('a')
  const stale = Promise.withResolvers<string>()
  vi.mocked(TestConnection).mockReturnValueOnce(stale.promise)
  const request = hosts.testConnection()
  await hosts.fetchHosts()
  stale.reject(new Error('obsolete'))
  await request
  expect(hosts.connectionError).toBe('')
})

it('previews an unsaved endpoint without credentials and requires independent confirmation', async () => {
  const form = ref({...endpoint(), id:''})
  const preview = useEndpointProbe(form)
  vi.mocked(ProbeEndpoint).mockResolvedValue(key)
  await preview.probe()
  expect(ProbeEndpoint).toHaveBeenCalledWith('original.test', 22)
  expect(preview.observed.value).toBe(key)
  preview.apply()
  expect(form.value.hostKeyFingerprint).toBe('')
  preview.confirmed.value = true
  preview.apply()
  expect(form.value.hostKeyFingerprint).toBe(key)
  form.value.port++
  expect(form.value.hostKeyFingerprint).toBe('')
  expect(preview.observed.value).toBe('')
  expect(preview.confirmed.value).toBe(false)
})

it('keeps stored pins on editor open and drops stale replies after an address change or reopen', async () => {
  const form = ref(endpoint())
  const preview = useEndpointProbe(form)
  form.value = {...endpoint(), hostKeyFingerprint:key}
  expect(form.value.hostKeyFingerprint).toBe(key)
  const first = Promise.withResolvers<string>()
  const second = Promise.withResolvers<string>()
  vi.mocked(ProbeEndpoint).mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
  const a = preview.probe()
  form.value.host = 'next.test'
  expect(form.value.hostKeyFingerprint).toBe('')
  const b = preview.probe()
  first.resolve(key)
  await a
  expect(preview.observed.value).toBe('')
  expect(preview.busy.value).toBe(true)
  form.value = endpoint()
  second.reject(new Error('obsolete error'))
  await b
  expect(preview.error.value).toBe('')
  expect(preview.busy.value).toBe(false)
})

it('blocks invalid port probes and malformed fingerprints', async () => {
  const form = ref(endpoint())
  const preview = useEndpointProbe(form)
  vi.mocked(ProbeEndpoint).mockClear().mockResolvedValue('not-a-key')
  form.value.port = 65536
  await preview.probe()
  expect(ProbeEndpoint).not.toHaveBeenCalled()
  form.value.port = 22
  await preview.probe()
  expect(preview.observed.value).toBe('')
  expect(preview.error.value).not.toBe('')
})

it('accepts OpenSSH base64 including slash and plus in HTML Unicode sets mode', () => {
  const html = new RegExp('^(?:' + fingerprintPattern + ')$', 'v')
  expect(html.test('SHA256:+/' + 'A'.repeat(41))).toBe(true)
  expect(html.test(key + '=')).toBe(false)
  expect(html.test('SHA256:short')).toBe(false)
})

it('discards a cancelled preview without changing the saved pin', async () => {
  const form = ref({...endpoint(), hostKeyFingerprint:key})
  const preview = useEndpointProbe(form)
  const pending = Promise.withResolvers<string>()
  vi.mocked(ProbeEndpoint).mockReturnValueOnce(pending.promise)
  const request = preview.probe()
  preview.discard()
  pending.resolve('SHA256:' + 'B'.repeat(43))
  await request
  expect(preview.observed.value).toBe('')
  expect(form.value.hostKeyFingerprint).toBe(key)
})

it('keeps the latest host list if reloads finish out of order', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  const pending = Promise.withResolvers<models.Host[]>()
  vi.mocked(GetHosts).mockReturnValueOnce(pending.promise).mockResolvedValueOnce([endpoint()])
  const first = hosts.fetchHosts()
  await hosts.fetchHosts()
  pending.resolve([{ ...endpoint(), host:'obsolete.test' }])
  await first
  expect(hosts.currentHost?.host).toBe('original.test')
})

it('blocks stale targets when configuration cannot be read and recovers on reload', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  vi.mocked(GetHosts).mockResolvedValueOnce([endpoint()]).mockRejectedValueOnce(new Error('unreadable'))
    .mockResolvedValueOnce([endpoint()])
  await hosts.fetchHosts()
  await hosts.fetchHosts()
  expect(hosts.loadFailed).toBe(true)
  expect(hosts.currentHost).toBeUndefined()
  await hosts.fetchHosts()
  expect(hosts.loadFailed).toBe(false)
  expect(hosts.currentHost?.id).toBe('a')
})

const other = { ...endpoint(), id:'b', host:'second.test', isDefault:true }

it('keeps the selected target when editing a different saved host', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  vi.mocked(GetHosts).mockResolvedValue([endpoint(), other])
  await hosts.fetchHosts()
  expect(hosts.currentHostId).toBe('b')
  await hosts.updateHost(endpoint())
  expect(UpdateHost).toHaveBeenCalled()
  expect(hosts.currentHostId).toBe('b')
})

it('requires an explicit selection after deleting the current target, even on reload', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  vi.mocked(GetHosts).mockResolvedValueOnce([endpoint(), other]).mockResolvedValueOnce([endpoint()])
  await hosts.fetchHosts()
  await hosts.deleteHost('b')
  expect(DeleteHost).toHaveBeenCalledWith('b')
  expect(hosts.currentHostId).toBe('')
  await hosts.fetchHosts()
  expect(hosts.currentHost).toBeUndefined()
})

it.each([null, {...other, port:2200}, {...other, user:'bob'}, {...other, hostKeyFingerprint:key}])(
  'does not silently redirect a queue after configuration reload %#', async replacement => {
    setActivePinia(createPinia())
    const hosts = useHostStore()
    vi.mocked(GetHosts).mockResolvedValueOnce([endpoint(), other])
      .mockResolvedValueOnce(replacement ? [endpoint(), replacement] : [endpoint()])
    await hosts.fetchHosts()
    await hosts.fetchHosts()
    expect(hosts.currentHostId).toBe('')
  })

it('does not target a newly saved host if refreshing its details fails', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  vi.mocked(AddHost).mockResolvedValueOnce(other)
  vi.mocked(GetHosts).mockRejectedValueOnce(new Error('unavailable'))
  await hosts.addHost(endpoint())
  expect(hosts.loadFailed).toBe(true)
  expect(hosts.currentHostId).toBe('')
})

it('recognizes a configuration conflict without masking unrelated errors', () => {
  const conflict = 'config.yaml changed outside CrateHop. Reload in Settings before continuing.'
  expect(isStaleConfig(conflict)).toBe(true)
  expect(isStaleConfig(new Error('save hosts: ' + conflict))).toBe(true)
  expect(isStaleConfig('file not found')).toBe(false)
})

it('prevents saving placeholder settings before native values have loaded', async () => {
  const { createSSRApp } = await import('vue')
  const { renderToString } = await import('vue/server-renderer')
  const { createI18n } = await import('vue-i18n')
  const { default: SettingsDialog } = await import('@/components/SettingsDialog.vue')
  const { default: en } = await import('@/i18n/en')
  const app = createSSRApp(SettingsDialog, {open:true}).use(createPinia())
    .use(createI18n({ legacy:false, locale:'en', messages:{en} }))
  const context = {teleports:{} as Record<string,string>}
  await renderToString(app, context)
  expect(context.teleports.body).toMatch(/<button[^>]*class="action primary"[^>]*disabled/)
})

it('retains an explicitly edited target when the native response omits an empty key path', async () => {
  setActivePinia(createPinia())
  const hosts = useHostStore()
  const edit = { ...endpoint(), host:'new.test', authMethod:'password', keyPath:'' }
  const saved = new models.Host({ ...edit, keyPath:undefined })
  vi.mocked(GetHosts).mockResolvedValueOnce([endpoint()]).mockResolvedValueOnce([saved])
  await hosts.fetchHosts()
  await hosts.updateHost(edit)
  expect(hosts.currentHost?.host).toBe('new.test')
})

it('localizes config lock errors without treating every error as a stale snapshot', () => {
  const t = (key:string) => key
  expect(configErrorText('Another CrateHop operation is using the configuration. Try again shortly.', t)).toBe('hosts.busy')
  expect(configErrorText('Cannot lock config.yaml. Check the configuration directory permissions.', t)).toBe('hosts.permissions')
  expect(configErrorText('timeout', t)).toBe('timeout')
})
