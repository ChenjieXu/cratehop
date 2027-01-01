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
  store.addImage('localhost:5000/foo','one')
  store.addImage('localhost:5000/foo','two')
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
  store.batchImport(new models.Manifest({images:Array.from({length:250}, (_,n) => ({name:'team/app',tag:String(n)}))}))
  store.addImage('other','1')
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
  store.addImage('app','1')
  store.addImage('app','2')
  store.addImage('agent','dev')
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
  store.addImage('one','1')
  vi.mocked(ListRemoteTags).mockResolvedValueOnce(['two:2']).mockResolvedValueOnce([])
  await store.checkRemoteStatus('a')
  store.batchImport(new models.Manifest({images:[{name:'two',tag:'2'}]}))
  expect(store.images.map(i => i.remoteExists)).toEqual([false, true])
  store.mergeLocal([{ name:'three', tag:'3', size:1024 }])
  expect(store.images.at(-1)?.remoteExists).toBe(false)
  expect(ListRemoteTags).toHaveBeenCalledTimes(1)
  await store.checkRemoteStatus('a')
  expect(store.images[1].remoteExists).toBe(false)
  await store.checkRemoteStatus('')
  store.addImage('four','latest')
  expect(store.images.every(i => i.remoteExists === undefined)).toBe(true)
})

it('clears a pending preview on disconnect and ignores its response', async () => {
  const store = useImageStore()
  store.addImage('one','1')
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

const cancelled = { taskId: 'current', totalImages: 2, completedImages: 0, failedImages: 0,
  skippedImages: 1, cancelledImages: 1, duration: 3 }

it('keeps cancelled tasks retryable when the final snapshot fails', async () => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  listeners.get('TaskStatusChanged')!({ taskId: 'a', newStatus: 'skipped' })
  listeners.get('TaskProgress')!({ taskId: 'b', step: 'transferring', progress: 61, speed: 400 })
  vi.mocked(GetTaskStatus).mockRejectedValueOnce(new Error('bridge disconnected'))
  await listeners.get('TaskCompleted')!(cancelled)
  expect(store.isRunning).toBe(false)
  expect(store.totalSpeed).toBe(0)
  expect(store.settled).toBe(2)
  expect(store.taskStatus.tasks[0].status).toBe('skipped')
  expect(store.taskStatus.tasks[1]).toMatchObject({status:'cancelled', progress:61, speed:0})
  expect(store.taskStatus.tasks[1].steps[2].status).toBe('cancelled')
})

it('replays fast completion once even when a stale running snapshot arrives', async () => {
  const store = useTaskStore()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(StartTransfer).mockReturnValueOnce(pending.promise)
  vi.mocked(GetTaskStatus).mockResolvedValue(runningBatch())
  const start = store.startTransfer('host', [], new models.TransferOptions({}), 'Target')
  listeners.get('TaskStatusChanged')!({ taskId: 'a', newStatus: 'skipped' })
  await listeners.get('TaskCompleted')!(cancelled)
  pending.resolve(runningBatch())
  await start
  expect(GetTaskStatus).toHaveBeenCalledTimes(1)
  expect(store.isRunning).toBe(false)
  expect(store.taskStatus?.tasks.map(t => t.status)).toEqual(['skipped','cancelled'])
  expect(store.history[0]).toMatchObject({ host: 'Target', status: 'cancelled' })
})

it('retains only the latest 500 ordered log events for large batches', () => {
  const store = useTaskStore()
  const log = listeners.get('LogMessage')!
  for (let i = 0; i < 5000; i++) log({ message: String(i), timestamp: 'now' })
  expect(store.logs).toHaveLength(500)
  expect(store.logs[0].message).toBe('4500')
  expect(store.logs[499].message).toBe('4999')
})

it('keeps a delayed completion on its original host while the next batch starts', async () => {
  const store = useTaskStore()
  store.target = 'First'
  store.taskStatus = Object.assign(runningBatch(), { isRunning:false, skippedImages:1, cancelledImages:1 })
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(StartTransfer).mockReturnValueOnce(pending.promise)
  const start = store.startTransfer('next', [], new models.TransferOptions({}), 'Second')
  await listeners.get('TaskCompleted')!(cancelled)
  pending.resolve(Object.assign(runningBatch(), { id:'next' }))
  await start
  expect(store.history[0].host).toBe('First')
  expect(store.target).toBe('Second')
  expect(store.isRunning).toBe(true)
  expect(GetTaskStatus).not.toHaveBeenCalled()
})

const inventoryFailure = { ...cancelled, failedImages: 2, skippedImages: 0, cancelledImages: 0,
  inventoryError: 'remote inventory unavailable: error 1' }

it.each(['rejected', 'running'])('restores retryable inventory failures when the snapshot is %s', async mode => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  for (const task of store.taskStatus.tasks) task.status = 'pending'
  if (mode === 'rejected') vi.mocked(GetTaskStatus).mockRejectedValueOnce(new Error('offline'))
  else vi.mocked(GetTaskStatus).mockResolvedValueOnce(runningBatch())
  await listeners.get('TaskCompleted')!(inventoryFailure)
  expect(store.isRunning).toBe(false)
  expect(store.settled).toBe(2)
  for (const task of store.taskStatus.tasks) {
    expect(task).toMatchObject({status: 'failed', error: inventoryFailure.inventoryError})
    expect(task.steps.every(step => step.status === 'pending')).toBe(true)
  }
})

it.each([
  { ...inventoryFailure, taskId: 'old' },
  { ...inventoryFailure, inventoryError: undefined },
  { ...inventoryFailure, failedImages: 1, completedImages: 1 },
])('does not infer inventory failures for unrelated or incomplete results %#', async event => {
  const store = useTaskStore()
  store.taskStatus = runningBatch()
  store.taskStatus.tasks[0].status = 'pending'
  await listeners.get('TaskCompleted')!(event)
  expect(store.taskStatus.tasks[0].status).toBe('pending')
})

it('keeps the existing queue selection when no retryable results were received', () => {
  const store = useImageStore()
  store.addImage('keep','one')
  store.query = 'keep'
  store.selectUnfinished(batch().tasks)
  expect(store.selectedImages.map(i => i.fullName)).toEqual(['keep:one'])
  expect(store.query).toBe('keep')
})

it('does not replace the selection with a partial set of failed rows', () => {
  const store = useImageStore()
  store.addImage('keep','one')
  const { tasks } = batch()
  tasks[0].status = 'failed'
  expect(store.selectUnfinished(tasks, 2)).toBe(false)
  expect(store.selectedImages.map(i => i.fullName)).toEqual(['keep:one'])
})

function finishedBatch() {
  const value = runningBatch()
  Object.assign(value, { isRunning:false, failedImages:1, cancelledImages:1 })
  value.tasks[0].status = 'failed'
  value.tasks[1].status = 'cancelled'
  return value
}

it('uses a complete snapshot directly and recovers missing rows once for the same batch', async () => {
  const store = useTaskStore()
  store.taskStatus = finishedBatch()
  expect(await store.finalResults()).toHaveLength(2)
  expect(GetTaskStatus).not.toHaveBeenCalled()
  store.taskStatus.tasks.pop()
  vi.mocked(GetTaskStatus).mockResolvedValueOnce(finishedBatch())
  expect(await store.finalResults()).toHaveLength(2)
  expect(GetTaskStatus).toHaveBeenCalledOnce()
})

it.each(['partial','old','running','duplicate','mismatch','injected','unavailable'])(
  'rejects %s refreshed results without replacing the visible batch', async kind => {
    const store = useTaskStore()
    store.taskStatus = finishedBatch()
    store.taskStatus.tasks[1].status = 'pending'
    const current = store.taskStatus
    const next = finishedBatch()
    if (kind === 'partial') next.tasks.pop()
    if (kind === 'old') next.id = 'old'
    if (kind === 'running') next.isRunning = true
    if (kind === 'duplicate') next.tasks[1].id = next.tasks[0].id
    if (kind === 'mismatch') next.tasks[1].status = 'failed'
    if (kind === 'injected') next.tasks[1].imageName = 'other\nextra'
    if (kind === 'unavailable') vi.mocked(GetTaskStatus).mockRejectedValueOnce(new Error('offline'))
    else vi.mocked(GetTaskStatus).mockResolvedValueOnce(next)
    expect(await store.finalResults()).toBeUndefined()
    expect(store.taskStatus).toBe(current)
  },
)

it('discards old results if another transfer takes over during refresh', async () => {
  const store = useTaskStore()
  store.taskStatus = finishedBatch()
  store.taskStatus.tasks.pop()
  const pending = Promise.withResolvers<models.TaskStatus>()
  vi.mocked(GetTaskStatus).mockReturnValueOnce(pending.promise)
  const result = store.finalResults()
  store.taskStatus = Object.assign(runningBatch(), { id:'new' })
  pending.resolve(finishedBatch())
  expect(await result).toBeUndefined()
  expect(store.taskStatus.id).toBe('new')
})

it('does not accept a different image under the same batch and row ID', async () => {
  const store = useTaskStore()
  store.taskStatus = finishedBatch()
  store.taskStatus.tasks.pop()
  const replaced = finishedBatch()
  replaced.tasks[0].imageName = 'unrelated'
  vi.mocked(GetTaskStatus).mockResolvedValueOnce(replaced)
  expect(await store.finalResults()).toBeUndefined()
  expect(store.taskStatus.tasks[0].imageName).toBe('foo')
})

it('checks apparently complete rows against the completion event before copying', async () => {
  const store = useTaskStore()
  store.taskStatus = finishedBatch()
  store.addHistoryRecord({ id:'current', status:'cancelled', total:2, completed:0,
    failed:0, cancelled:2, skipped:0, duration:'1s', host:'target', time:'now' })
  vi.mocked(GetTaskStatus).mockResolvedValueOnce(finishedBatch())
  expect(await store.finalResults()).toBeUndefined()
  expect(GetTaskStatus).toHaveBeenCalledOnce()
})
