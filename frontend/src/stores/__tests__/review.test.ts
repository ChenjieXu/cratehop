import { expect, it } from 'vitest'
import { createPinia } from 'pinia'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createI18n } from 'vue-i18n'
import TransferReview from '@/components/TransferReview.vue'
import TransferRow from '@/components/TransferRow.vue'
import { useImageStore } from '../image'
import en from '@/i18n/en'
import zh from '@/i18n/zh'

it.each(['en','zh'])('reviews the full selection and limits rendered rows (%s)', async locale => {
  const app = createSSRApp(TransferReview, {
    host:{name:'Test host', host:'host.invalid', user:'test', port:22},
    options:{skipExisting:false, stream:true},
  }).use(createPinia()).use(createI18n({ legacy:false, locale, messages:{en,zh} }))
  const store = useImageStore()
  store.mergeLocal(Array.from({length:100},(_,i)=>({name:'app',tag:String(i),size:0})))
  store.selectAll()
  store.images[0].remoteExists = true
  store.images[1].remoteExists = false
  store.query = 'app:0'
  const context = {teleports:{} as Record<string,string>}
  await renderToString(app,context)
  const html = context.teleports.body
  expect(html).toContain('Test host')
  expect(html).toContain(locale === 'en' ? 'Cancel' : '取消')
  expect(html).toContain('app:0')
  expect(html).toContain('app:1')
  expect(html).toContain('99')
  expect(html).toContain('98')
  expect(html).toContain(locale === 'en' ? 'May replace' : '可能替换')
  expect(html.match(/<li\b/g)?.length).toBeLessThanOrEqual(6)
  expect(store.selectedImages).toHaveLength(100)
})

it('explains why a failed inventory check blocked the batch without blaming the pull step', async () => {
  const app = createSSRApp(TransferRow, {stream:false,task:{
    imageName:'api',imageTag:'latest',status:'failed',error:'remote inventory unavailable: error 1',
    steps:[{name:'pulling',status:'failed'}],
  }}).use(createI18n({legacy:false,locale:'zh',messages:{en,zh}}))
  const html = await renderToString(app)
  expect(html).toContain('未发送')
  expect(html).not.toContain('class="stages"')
})

it.each(['en','zh'])('shows both endpoints for a redirected retry even with identical display names (%s)', async locale => {
  const app = createSSRApp(TransferReview, {
    host:{name:'NAS',host:'new.invalid',user:'deploy',port:22},
    previous:{name:'NAS',host:'old.invalid',user:'ops',port:2222},
    options:{skipExisting:true,stream:false},
  }).use(createPinia()).use(createI18n({legacy:false,locale,messages:{en,zh}}))
  useImageStore().addImage('example', 'latest')
  const context = {teleports:{} as Record<string,string>}
  await renderToString(app,context)
  const html = context.teleports.body
  expect(html).toContain('deploy@new.invalid')
  expect(html).toContain('ops@old.invalid')
  expect(html).toContain('2222')
  expect(html).toContain(locale === 'zh' ? '上次目标' : 'Previous destination')
})
