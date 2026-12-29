import { expect, it } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import ImageTable from '@/components/ImageTable.vue'
import en from '@/i18n/en'
import zh from '@/i18n/zh'

it.each([['zh', '预览示例清单'],['en','Preview sample list']])('offers a local preview before configuring an SSH host in %s',async (locale, action) => {
  const app = createSSRApp(ImageTable).use(createPinia()).use(createI18n({legacy:false,locale,messages:{en,zh}}))
  const output = await renderToString(app)
  expect(output).toContain(action)
  expect(output).not.toContain('<table')
})
