import { beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { models } from '../../../wailsjs/go/models'
import { ParseManifest } from '../../../wailsjs/go/main/App'
import { ClipboardSetText } from '../../../wailsjs/runtime/runtime'
import { useImageStore } from '../image'
import { readManifest } from '@/utils/manifest'

vi.mock('../../../wailsjs/go/main/App', () => ({ ParseManifest:vi.fn() }))
vi.mock('../../../wailsjs/runtime/runtime', () => ({ ClipboardSetText:vi.fn() }))

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
})

const sample = () => new models.Manifest({
  images:[{name:'registry.test:5000/project/api', tag:'latest'}, {name:'cache',tag:'1.1'}],
  duplicates:1,
  issues:[],
})

it('decodes UTF-8 once and sends comments, whitespace and registry ports to the shared parser', async () => {
  const raw = '# Example\r\n\n  registry.test:5000/project/api  \ncache:1.1\ncache:1.1\n'
  const file = new File(['\uFEFF' + raw], 'images.LIST')
  vi.mocked(ParseManifest).mockResolvedValueOnce(sample())
  const store = useImageStore()
  store.addImage('cache','1.1')
  store.deselectAll()
  const parsed = await readManifest(file)
  expect(ParseManifest).toHaveBeenCalledWith(raw)
  expect(store.images).toHaveLength(1)
  expect(store.manifestSummary(parsed)).toMatchObject({existing:1, additions:[{name:'registry.test:5000/project/api'}]})
  expect(store.batchImport(parsed)).toBe(1)
  expect(store.selectedImages.map(i => i.fullName)).toEqual(['registry.test:5000/project/api:latest'])
  expect(store.batchImport(parsed)).toBe(0)
  expect(ParseManifest).toHaveBeenCalledTimes(1)
})

it('prevents partial import if the parser reports any line error', async () => {
  const store = useImageStore()
  const parsed = new models.Manifest({...sample(), issues:[{line:4,code:'invalid_reference'}]})
  vi.mocked(ParseManifest).mockResolvedValueOnce(parsed)
  expect(store.batchImport(await readManifest('INVALID NAME'))).toBe(0)
  expect(ParseManifest).toHaveBeenCalledWith('INVALID NAME')
  expect(store.images).toHaveLength(0)
})

it('accepts a 1 MiB text file but blocks oversize, invalid UTF-8 and unexpected formats before parsing', async () => {
  const limit = 1024 * 1024
  vi.mocked(ParseManifest).mockResolvedValue(sample())
  await readManifest(new File([' '.repeat(limit)], 'refs.txt'))
  await expect(readManifest(new File([' '.repeat(limit + 1)], 'refs.txt'))).rejects.toThrow('tooLarge')
  await expect(readManifest(new File([new Uint8Array([0xff])], 'refs.txt'))).rejects.toThrow('encoding')
  await expect(readManifest(new File(['example'], 'refs.yaml'))).rejects.toThrow('extension')
  expect(ParseManifest).toHaveBeenCalledTimes(1)
})

it('copies selected references only, including filtered selections, and reports refusal', async () => {
  const store = useImageStore()
  store.batchImport(sample())
  store.addImage('unselected','latest')
  store.toggleSelect(2)
  store.query='cache'
  vi.mocked(ClipboardSetText).mockResolvedValueOnce(true).mockResolvedValueOnce(false)
  await expect(store.copySelected()).resolves.toEqual({count:2, needsSplit:false})
  expect(ClipboardSetText).toHaveBeenCalledWith('registry.test:5000/project/api:latest\ncache:1.1\n')
  await expect(store.copySelected()).rejects.toThrow()
  store.deselectAll()
  await expect(store.copySelected()).resolves.toEqual({count:0, needsSplit:false})
  expect(ClipboardSetText).toHaveBeenCalledTimes(2)
})

it.each([
  [10_000, 1, false],
  [10_001, 1, true],
  [10_000, 94, true],
] as const)('flags a copied list of %i images with a %i-character prefix when it needs splitting', async (count, width, needsSplit) => {
  const store = useImageStore()
  const prefix = 'a'.repeat(width)
  const images = Array.from({length:count}, (_, i) => ({name:prefix + String(i).padStart(5,'0'), tag:'latest'}))
  store.batchImport(new models.Manifest({images:images.slice(0,10_000)}))
  if (count > 10_000) store.addImage(images[10_000].name, 'latest')
  vi.mocked(ClipboardSetText).mockResolvedValue(true)
  expect(await store.copySelected()).toEqual({count, needsSplit})
  expect(vi.mocked(ClipboardSetText).mock.calls[0][0].trimEnd().split('\n')).toHaveLength(count)
})

it('copies unique failed and cancelled references in batch order without touching the queue', async () => {
  const store = useImageStore()
  store.addImage('keep', 'one')
  store.query = 'hidden'
  store.filter = 'missing'
  const original = JSON.stringify(store.$state)
  const failed = { status:'failed', imageName:'registry.test:5000/team/api', imageTag:'v1',
    error:'secret@host /private/file', remotePath:'/private/archive' }
  vi.mocked(ClipboardSetText).mockResolvedValue(true)
  const result = await store.copyUnfinished([
    failed, { ...failed, status:'completed', imageName:'done' },
    { ...failed, status:'cancelled', imageName:'other' },
    { ...failed, status:'skipped', imageName:'skipped' }, failed,
  ])
  expect(result).toEqual({ count:2, needsSplit:false })
  expect(ClipboardSetText).toHaveBeenCalledExactlyOnceWith('registry.test:5000/team/api:v1\nother:v1\n')
  expect(JSON.stringify(store.$state)).toBe(original)
})

it('does not write an empty list and reports a clipboard failure without selecting retry rows', async () => {
  const store = useImageStore()
  const row = { status:'completed', imageName:'done', imageTag:'one' }
  expect((await store.copyUnfinished([row])).count).toBe(0)
  expect(ClipboardSetText).not.toHaveBeenCalled()
  vi.mocked(ClipboardSetText).mockResolvedValue(false)
  await expect(store.copyUnfinished([{ ...row, status:'failed' }])).rejects.toThrow()
  expect(store.images).toHaveLength(0)
})
