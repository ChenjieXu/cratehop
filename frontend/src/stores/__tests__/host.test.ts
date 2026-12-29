import { createPinia, setActivePinia } from 'pinia'
import { it, expect, vi } from 'vitest'
import { TestConnection } from '../../../wailsjs/go/main/App'
import { useHostStore } from '../host'

vi.mock('../../../wailsjs/go/main/App', () => ({ TestConnection: vi.fn() }))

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
