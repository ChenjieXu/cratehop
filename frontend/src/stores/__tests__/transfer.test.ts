import { beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { models } from '../../../wailsjs/go/models'
import { GetTaskStatus, ListRemoteTags } from '../../../wailsjs/go/main/App'
import { useImageStore } from '../image'
import { useTaskStore } from '../task'

const listeners = new Map<string, (data: unknown) => void>()
vi.mock('../../../wailsjs/runtime/runtime', () => ({
  EventsOn: (name: string, fn: (data: unknown) => void) => listeners.set(name, fn),
}))
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetTaskStatus: vi.fn(),
  ListRemoteTags: vi.fn(),
  RemoteImageExists: vi.fn(),
}))

beforeEach(() => {
  vi.resetAllMocks()
  setActivePinia(createPinia())
  useTaskStore().initEventListeners()
})

it('checks all imported tags in one request and keeps automatic discovery unselected', async () => {
  const store = useImageStore()
  store.batchImport('localhost:5000/foo:one\nlocalhost:5000/foo:two')
  const remote = [new models.ImageInfo({ name: 'localhost:5000/foo', tag: 'two' })]
  vi.mocked(ListRemoteTags).mockResolvedValue(['localhost:5000/foo:two'])
  await store.checkRemoteStatus('A')
  expect(ListRemoteTags).toHaveBeenCalledTimes(1)
  expect(store.selectedImages.map(i => i.remoteExists)).toEqual([false, true])
  store.replaceWithLocal(remote)
  expect(store.selectedImages).toHaveLength(0)
})

it('ignores stale host results and clears flags after disconnect or error', async () => {
  const store = useImageStore()
  store.addImage('foo', 'one')
  const pending = Promise.withResolvers<string[]>()
  vi.mocked(ListRemoteTags).mockReturnValueOnce(pending.promise).mockResolvedValueOnce([])
  const first = store.checkRemoteStatus('A')
  await store.checkRemoteStatus('B')
  pending.resolve(['foo:one'])
  await first
  expect(store.images[0].remoteExists).toBe(false)
  vi.mocked(ListRemoteTags).mockRejectedValueOnce(new Error('offline'))
  await store.checkRemoteStatus('C')
  expect(store.images[0].remoteExists).toBeUndefined()
  store.setRemoteExists('foo:one', true)
  await store.checkRemoteStatus('')
  expect(store.images[0].remoteExists).toBeUndefined()
})

const batch = () => new models.TaskStatus({
  id: 'current', totalImages: 2, isRunning: true, overallProgress: 0,
  completedImages: 0, failedImages: 0, skippedImages: 0,
  tasks: ['a', 'b'].map(id => ({
    id, imageName: 'foo', imageTag: 'one', status: 'transferring', progress: 0, steps: [],
  })),
})

it('updates by task id only and ignores late or duplicate progress', () => {
  const store = useTaskStore()
  store.taskStatus = batch()
  const progress = listeners.get('TaskProgress')!
  const update = { imageName: 'foo:one', taskId: 'b', progress: 65, speed: 200 }
  progress(update)
  progress(update)
  progress({ ...update, taskId: 'old', progress: 95 })
  expect(store.taskStatus.tasks.map(t => t.progress)).toEqual([0, 65])
  expect(store.overallProgress).toBe(32.5)
})

it('records cancellation once even when an older refresh is still pending', async () => {
  const store = useTaskStore()
  store.taskStatus = batch()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(GetTaskStatus).mockReturnValueOnce(pending.promise)
    .mockResolvedValue(Object.assign(batch(), { isRunning: false }))
  const stale = store.refreshStatus()
  const event = { taskId: 'current', totalImages: 2, failedImages: 0, completedImages: 0,
    skippedImages: 0, cancelledImages: 2, duration: 4 }
  await listeners.get('TaskCompleted')!(event)
  await listeners.get('TaskCompleted')!(event)
  pending.resolve(batch())
  await stale
  expect(store.isRunning).toBe(false)
  expect(store.history).toHaveLength(1)
  expect(store.history[0]).toMatchObject({ id: 'current', status: 'cancelled', cancelled: 2 })
})

it('reflects failures and skipped images without waiting for a full status refresh', () => {
  vi.useFakeTimers()
  try {
    const store = useTaskStore()
    store.taskStatus = batch()
    listeners.get('TaskProgress')!({ taskId: 'a', progress: 65, speed: 200 })
    const change = listeners.get('TaskStatusChanged')!
    change({ taskId: 'b', newStatus: 'skipped' })
    change({ taskId: 'a', newStatus: 'failed' })
    change({ taskId: 'a', newStatus: 'failed' })
    listeners.get('TaskFailed')!({ taskId: 'a', error: 'upload interrupted' })
    listeners.get('TaskProgress')!({ taskId: 'a', progress: 70, speed: 300 })
    expect(store.taskStatus).toMatchObject({ failedImages: 1, skippedImages: 1, overallProgress: 50 })
    expect(store.taskStatus.tasks[0]).toMatchObject({ error: 'upload interrupted', speed: 0 })
    expect(store.taskStatus.tasks[1].progress).toBe(100)
  } finally {
    vi.useRealTimers()
  }
})

it('defaults a registry reference with a port but no tag to latest', () => {
  const store = useImageStore()
  store.batchImport('registry.example.org:5000/team/tool')
  expect(store.images[0].fullName).toBe('registry.example.org:5000/team/tool:latest')
})

it('passes the current sudo choice to the batch preview', async () => {
  const store = useImageStore()
  store.addImage('foo', 'one')
  vi.mocked(ListRemoteTags).mockResolvedValue([])
  await store.checkRemoteStatus('A', true)
  expect(ListRemoteTags).toHaveBeenCalledWith('A', true)
})

it('prepares only failed or cancelled items for a deliberate retry', () => {
  const store = useImageStore()
  store.addImage('keep', 'one')
  const { tasks } = batch()
  tasks[0].status = 'completed'
  tasks[1].status = 'cancelled'
  tasks[1].imageTag = 'two'
  store.selectUnfinished(tasks)
  expect(store.selectedImages.map(i=>i.fullName)).toEqual(['foo:two'])
  expect(store.images[0].name).toBe('keep')
})
