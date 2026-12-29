import { expect, it } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import { models } from '../../../wailsjs/go/models'
import ManifestPreview from '@/components/ManifestPreview.vue'
import ProgressPanel from '@/components/ProgressPanel.vue'
import ImageTable from '@/components/ImageTable.vue'
import SidebarOptions from '@/components/SidebarOptions.vue'
import { useTaskStore } from '../task'
import { useImageStore } from '../image'
import en from '@/i18n/en'
import zh from '@/i18n/zh'

function screen(component: Parameters<typeof createSSRApp>[0], locale = 'en', props = {}) {
  return createSSRApp(component, props).use(createPinia())
    .use(createI18n({legacy:false,locale,messages:{en,zh}}))
}

it('bounds the number of rendered images for large inventories', async () => {
  const app = screen(ImageTable)
  useImageStore().batchImport(new models.Manifest({images:Array.from({length:2000},(_,i) => ({name:'docker/app',tag:String(i)}))}))
  const output = await renderToString(app)
  expect(output.match(/<tr\b/g)?.length).toBeLessThan(100)
  expect(output).toContain('2000')
})

it.each([
  ['zh', 'Streaming image: 1048576 bytes', '1.00 MB'],
  ['en', 'Resuming upload at 2048 bytes', '2.00 KB'],
  ['zh', 'Verifying archive', '校验归档'],
])('shows localized stream and archive details for %s / %s', async (locale, message, label) => {
  const app = screen(ProgressPanel, locale)
  useTaskStore().taskStatus = new models.TaskStatus({
    id:'batch', totalImages:1, isRunning:true, overallProgress:50,
    completedImages:0, failedImages:0, skippedImages:0, cancelledImages:0,
    tasks:[{ id:'a', status:'transferring', imageName:'foo', imageTag:'one', progress:50, speed:2048,
      steps:['pulling','saving','transferring','loading'].map((name, index)=>({
        name, progress:0, status:index===2 ? name : 'pending', message:index===2 ? message : '',
      })),
    }],
  })
  const html = await renderToString(app)
  expect(html).toContain(label)
  if (message.startsWith('Streaming')) {
    expect(html).not.toContain('50%')
    expect(html).toContain('2.00 KB/s')
  }
})

it('limits verified resume to archive mode and explains its requirements', async () => {
  const modelValue = {stream:false, resume:true, remotePath:'/tmp', concurrency:1}
  expect(await renderToString(screen(SidebarOptions, 'zh', {modelValue}))).toContain('sha256sum')
  expect(await renderToString(screen(SidebarOptions, 'en', {modelValue:{...modelValue, stream:true}}))).not.toContain('sha256sum')
})

it('exposes a partial selection on the table header', async () => {
  const app = screen(ImageTable)
  const images = useImageStore()
  images.addImage('one','latest')
  images.addImage('two','latest')
  images.images[0].selected = false
  expect(await renderToString(app)).toContain('aria-checked="mixed"')
})

it.each([true, false])('matches the summary meter to the footer in stream mode %s', async stream => {
  const app = screen(ProgressPanel)
  const store = useTaskStore()
  store.stream = stream
  store.taskStatus = new models.TaskStatus({
    id:'b', totalImages:4, isRunning:true, overallProgress:60,
    completedImages:1, failedImages:0, skippedImages:0, cancelledImages:0, tasks:[],
  })
  const meter = (await renderToString(app)).match(/<progress[^>]*>/)?.[0]
  expect(meter).toContain(stream ? 'value="1"' : 'value="60"')
  expect(meter).toContain(stream ? 'max="4"' : 'max="100"')
})

it.each(['zh','en'])('displays physical line numbers, blocks all changes and bounds large errors (%s)', async locale => {
  const manifest = new models.Manifest({
    images:[{name:'ok',tag:'1'}], duplicates:1,
    issues:Array.from({length:10_000}, (_,index) => ({
      line:index + 23, code:index === 0 ? 'digest_unsupported' : 'invalid_reference',
    })),
  })
  const app = screen(ManifestPreview, locale, {name:'images.list', manifest})
  const context = {teleports:{} as Record<string,string>}
  await renderToString(app, context)
  const html = context.teleports.body
  expect(html).toContain(locale==='en' ? 'Line 23' : '第 23 行')
  expect(html).toContain(locale==='en' ? 'Digest references' : '不支持摘要引用')
  expect(html.match(/<li\b/g)).toHaveLength(8)
  expect(html).toMatch(/<button[^>]*primary[^>]*disabled/)
  expect(useImageStore().images).toHaveLength(0)
})

it('offers only new images for confirmation without modifying the current selection', async () => {
  const manifest = new models.Manifest({images:[{name:'nginx',tag:'latest'},{name:'api',tag:'v2'}],duplicates:2,issues:[]})
  const app = screen(ManifestPreview, 'en', {name:'images.txt',manifest})
  const store = useImageStore()
  store.addImage('nginx','latest')
  store.deselectAll()
  const context = {teleports:{} as Record<string,string>}
  await renderToString(app,context)
  const html = context.teleports.body
  expect(html).toContain('api:v2')
  expect(html).not.toContain('nginx:latest')
  expect(html).toContain('Import 1')
  expect(store.selectedImages).toHaveLength(0)
  expect(store.images).toHaveLength(1)
})
