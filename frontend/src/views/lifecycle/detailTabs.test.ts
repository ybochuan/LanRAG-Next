import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import test from 'node:test'

const source = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
const tabList = source.match(/<nav class="detail-tabs"[\s\S]*?<\/nav>/)?.[0] ?? ''

test('detail tabs reuse the workbench manual-activation keyboard pattern across visible groups', () => {
  assert.match(tabList, /@keydown="moveTabFocus"/)
  assert.match(tabList, /in visibleDetailGroups/)
  assert.match(tabList, /:tabindex="detailTab===item.key \? 0 : -1"/)
  assert.match(tabList, /:disabled="detailLocked"/)
  assert.match(tabList, /@click="detailTab=item.key"/)
  assert.doesNotMatch(tabList, /@focus=/)
})

test('all drawer tabs control the persistent panel labelled by the active tab', () => {
  assert.match(tabList, /:id="'detail-tab-'\+item.key"/)
  assert.match(tabList, /aria-controls="panel-document-detail"/)
  const panel = source.match(/<div ref="drawerBody"[^>]*>/)?.[0] ?? ''
  assert.match(panel, /id="panel-document-detail"/)
  assert.match(tabList, /v-if="!nativeGovernancePending"/)
  assert.match(panel, /:role="nativeGovernancePending \? undefined : 'tabpanel'"/)
  assert.match(panel, /:aria-labelledby="nativeGovernancePending \? undefined : 'detail-tab-'\+detailTab"/)
})

test('keyboard walks the visible enabled tabs without activating a document action', async (t) => {
  const { moveTabFocus } = await import('./model')
  let focus = -1
  const tabs = Array.from({ length: 3 }, (_, i) => ({ focus: () => { focus = i } }))
  const list = { querySelectorAll(selector: string) {
    assert.equal(selector, '[role="tab"]:not([disabled])')
    return tabs
  } }
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'getComputedStyle')
  Object.defineProperty(globalThis, 'getComputedStyle', { configurable: true, value: () => ({ direction: 'ltr' }) })
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'getComputedStyle', previous)
    else Reflect.deleteProperty(globalThis, 'getComputedStyle')
  })
  function press(key: string, target: object) {
    let consumed = false
    focus = -1
    moveTabFocus({ key, currentTarget: list, target, preventDefault() { consumed = true } } as unknown as KeyboardEvent)
    return [focus, consumed]
  }
  assert.deepEqual(press('ArrowRight', tabs[2]), [0, true])
  assert.deepEqual(press('ArrowLeft', tabs[0]), [2, true])
  assert.deepEqual(press('Home', tabs[1]), [0, true])
  assert.deepEqual(press('End', tabs[1]), [2, true])
  assert.deepEqual(press('ArrowRight', {}), [-1, false])
  assert.deepEqual(press('Enter', tabs[1]), [-1, false])
  assert.deepEqual(press('Tab', tabs[1]), [-1, false])
})
