// Embedded only in the native test binary. Exercise the real Wails bridge.
(async () => {
  const find = selector => document.querySelector(selector)
  const all = selector => Array.from(document.querySelectorAll(selector))
  async function until(label, ready) {
    for (let i = 0; i < 160; i++) {
      if (ready()) return
      await new Promise(resolve => setTimeout(resolve, 50))
    }
    throw new Error(label)
  }

  await until('empty queue', () => find('.welcome button'))
  find('.welcome button').click()
  await until('native manifest parser', () => find('dialog[open] .references'))
  const counts = all('dialog[open] dd').map(node => node.textContent).join(',')
  if (counts !== '3,1,0,0' || find('tbody tr')) throw new Error('unexpected sample preview')
  find('dialog[open] .buttons .action:not(.primary)').click()
  await until('cancel without import', () => !find('dialog[open]') && find('.welcome button'))
  find('.welcome button').click()
  await until('reopened preview', () => find('dialog[open] .buttons .primary'))
  find('dialog[open] .buttons .primary').click()
  await until('three selected images', () => all('tbody tr.selected').length === 3)
  if (!find('.runbar .primary').disabled) throw new Error('send enabled without a host')

  const field = find('.queue input[type=search]')
  field.value = 'alpine:latest'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  await until('filtered queue', () => all('tbody tr').length === 1 && find('tbody').textContent.includes('alpine'))
  find('tbody [role=checkbox]').click()
  await until('selection retained across filters', () => find('.runbar .selection b').textContent === '2')
})().then(
  () => window.runtime.EventsEmit('SmokeFinished', 'ok'),
  err => window.runtime.EventsEmit('SmokeFinished', String(err))
)
