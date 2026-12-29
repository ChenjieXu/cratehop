import { beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { models } from '../../../wailsjs/go/models'
import { GetTaskStatus, ListRemoteTags, StartTransfer } from '../../../wailsjs/go/main/App'
import { useImageStore } from '../image'
import { useTaskStore } from '../task'

const listeners = new Map<string, (data: unknown) => void>()
vi.mock('../../../wailsjs/runtime/runtime', () => ({
  EventsOn: (name: string, fn: (data: unknown) => void) => listeners.set(name, fn),
}))
vi.mock('../../../wailsjs/go/main/App', () => ({
  GetTaskStatus: vi.fn(),
  StartTransfer: vi.fn(),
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

it('selects all matches across pages and leaves hidden results untouched', () => {
  const store = useImageStore()
  store.batchImport(Array.from({length: 250}, (_, n) => 'team/app:' + n).join('\n') + '\nother:1')
  store.query = ' TEAM/APP: '
  store.setFilteredSelection(false)
  expect(store.selectedImages.map(i => i.name)).toEqual(['other'])
  store.setRemoteExists('team/app:100', false)
  store.filter = 'missing'
  store.setFilteredSelection(true)
  expect(store.selectedImages.map(i => i.fullName)).toEqual(['team/app:100', 'other:1'])
  store.filter = 'selected'
  expect(store.filteredImages.map(i => i.tag)).toEqual(['100'])
  store.setFilteredSelection(false)
  expect(store.filteredImages).toHaveLength(0)
  expect(store.selectedImages[0].name).toBe('other')
})

function runningBatch() {
  const status = batch()
  status.cancelledImages = 0
  for (const task of status.tasks) {
    task.speed = 0
    task.steps = ['pulling','saving','transferring','loading'].map(name =>
      new models.StepStatus({ name, status: 'pending', progress: 0, message: '' }))
  }
  return status
}

it('synchronizes stage, message and aggregate throughput without delayed polling', () => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  const event = listeners.get('TaskProgress')!
  event({taskId:'a', step:'transferring', progress:65, speed:200, message:'Resuming upload at 1024 bytes'})
  event({taskId:'b', step:'transferring', progress:55, speed:300, message:'Uploading archive'})
  const task = store.taskStatus.tasks[0]
  expect(task.steps[2]).toMatchObject({status:'transferring', progress:60, message:'Resuming upload at 1024 bytes'})
  expect(store.totalSpeed).toBe(500)
  event({taskId:'a', step:'transferring', progress:74.75, speed:0, message:'Verifying archive'})
  expect(task.steps[2].message).toBe('Verifying archive')
  listeners.get('TaskStatusChanged')!({taskId:'b', newStatus:'cancelled'})
  listeners.get('TaskStatusChanged')!({taskId:'b', newStatus:'cancelled'})
  expect(store.taskStatus.cancelledImages).toBe(1)
  expect(store.totalSpeed).toBe(0)
  expect(store.taskStatus.tasks[1].steps[2].status).toBe('cancelled')
})

it('does not roll transfer back on concurrent export completion or a stale status response', async () => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(GetTaskStatus).mockReturnValueOnce(pending.promise)
  const refresh = store.refreshStatus()
  const event = listeners.get('TaskProgress')!
  event({taskId:'a', step:'transferring', progress:50, speed:800, message:'Streaming image: 1024 bytes'})
  event({taskId:'a', step:'saving', progress:50, speed:0, message:'Export complete'})
  pending.resolve(runningBatch())
  await refresh
  expect(store.taskStatus.tasks[0].steps[1].status).toBe('completed')
  expect(store.taskStatus.tasks[0].steps[2].message).toBe('Streaming image: 1024 bytes')
  expect(store.taskStatus.tasks[0].speed).toBe(800)
  expect(store.taskStatus.tasks[0].status).toBe('transferring')
})

it('applies a final snapshot even if a late progress event arrived during the request', async () => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(GetTaskStatus).mockReturnValueOnce(pending.promise)
  const completion = listeners.get('TaskCompleted')!({ taskId:'current', totalImages:2,
    completedImages:1, failedImages:1, skippedImages:0, cancelledImages:0, duration:10 })
  listeners.get('TaskProgress')!({ taskId:'a', step:'transferring', progress:62, speed:8980 })
  pending.resolve(Object.assign(runningBatch(), {isRunning:false, completedImages:1, failedImages:1}))
  await completion
  expect(store.isRunning).toBe(false)
  expect(store.totalSpeed).toBe(0)
  expect(store.history[0].status).toBe('partial')
})

it('can narrow an existing selection to the filter without clearing matching items', () => {
  const store = useImageStore()
  store.batchImport('app:1\napp:2\nagent:dev')
  store.query='app:'
  expect(store.hiddenSelected).toBe(1)
  store.clearHiddenSelection()
  expect(store.selectedImages.map(img => img.fullName)).toEqual(['app:1','app:2'])
  expect(store.hiddenSelected).toBe(0)
})

it('retains native progress events dispatched before start returns', async () => {
  const store = useTaskStore()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(StartTransfer).mockReturnValueOnce(pending.promise)
  const start = store.startTransfer('target', [], new models.TransferOptions({stream:true}), 'Target')
  listeners.get('TaskProgress')!({taskId:'b', step:'transferring', progress:50,
    speed:3072, message:'Streaming image: 3072 bytes'})
  pending.resolve(runningBatch())
  await start
  expect(store.stream).toBe(true)
  expect(store.target).toBe('Target')
  expect(store.totalSpeed).toBe(3072)
  expect(store.taskStatus?.tasks[1].steps[2].message).toBe('Streaming image: 3072 bytes')
  expect(GetTaskStatus).not.toHaveBeenCalled()
})

it('reuses the displayed inventory across queue edits until an explicit refresh', async () => {
  const store = useImageStore()
  store.batchImport('one:1')
  vi.mocked(ListRemoteTags).mockResolvedValueOnce(['two:2']).mockResolvedValueOnce([])
  await store.checkRemoteStatus('a')
  store.batchImport('two:2')
  expect(store.images.map(i => i.remoteExists)).toEqual([false, true])
  store.mergeLocal([{ name:'three', tag:'3', size:1024 }])
  expect(store.images.at(-1)?.remoteExists).toBe(false)
  expect(ListRemoteTags).toHaveBeenCalledTimes(1)
  await store.checkRemoteStatus('a')
  expect(store.images[1].remoteExists).toBe(false)
  await store.checkRemoteStatus('')
  store.batchImport('four')
  expect(store.images.every(i => i.remoteExists === undefined)).toBe(true)
})

it('clears a pending preview on disconnect and ignores its response', async () => {
  const store = useImageStore()
  store.batchImport('one:1')
  const pending = Promise.withResolvers<string[]>()
  vi.mocked(ListRemoteTags).mockReturnValueOnce(pending.promise)
  const job = store.checkRemoteStatus('a')
  expect(store.checkingRemote).toBe(true)
  await store.checkRemoteStatus('')
  expect(store.checkingRemote).toBe(false)
  pending.resolve(['one:1'])
  await job
  expect(store.images[0].remoteExists).toBeUndefined()
})
