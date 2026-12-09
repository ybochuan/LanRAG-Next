import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { requestFence } from '../lifecycle/model'

const sfc = parse(readFileSync(new URL('./DocumentPicker.vue', import.meta.url), 'utf8')).descriptor
const code = ts.transpileModule(sfc.scriptSetup!.content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
const inputGuard = sfc.template!.content.match(/<label v-if="([^"]+)"/)![1]
const rows = Array.from({ length: 301 }, (_, i) => ({ document_id: String(i + 1), title: '标题 ' + (i + 1) }))
const settle = () => new Promise<void>(resolve => setImmediate(resolve))

function fixture(includeInactive: boolean, count = 301) {
  const props = vue.reactive({ kb: 'one', includeInactive, searchable: false, modelValue: '', exclude: '101' })
  const requests: Array<{ kb: string; state: string; kw: string }> = []
  let finishSlow!: () => void
  let timer: (() => void) | undefined
  const modules: Record<string, unknown> = {
    vue: { ...vue, onBeforeUnmount: () => {} }, 'vue-i18n': { useI18n: () => ({ t: (k: string) => k }) },
    '../lifecycle/model': { requestFence }, '@/api/requestCache': { cached: (_: string, f: () => unknown) => f(), cacheKey: () => '' },
    '@/api/lifecycle': { overview: async (kb: string, page: number, state: string, kw: string, size: number) => {
      requests.push({ kb, state, kw })
      if (kw === 'slow') await new Promise<void>(resolve => { finishSlow = resolve })
      const result = !kw ? rows.slice(0, count) : kw === 'missing' ? [] : [rows[100], rows[200]]
      return { total: result.length, documents: result.slice((page - 1) * size, page * size) }
    } },
  }
  const scope = vue.effectScope()
  const v = scope.run(() => new Function('require', 'exports', 'defineProps', 'defineEmits', 'setTimeout', 'clearTimeout', code +
    '\nreturn {keyword,options,loading,chooseValue,serverMode}')(
    (k: string) => modules[k], {}, () => props, () => (event: string, id: string) => { if (event === 'update:modelValue') props.modelValue = id },
    (f: () => void) => { timer = f; return 1 }, () => { timer = undefined },
  ))
  const searchVisible = () => new Function('searchable', 'serverMode', 'return !!(' + inputGuard + ')')(props.searchable, v.serverMode.value)
  return { props, requests, v, searchVisible, stop: () => scope.stop(), finish: () => finishSlow(), runTimer() { const f = timer; timer = undefined; f?.() } }
}

for (const [role, inactive] of [['关系列表', true], ['手动修订来源', false]] as const) {
  test(role + ': large library exposes remote search and keeps original filename hits', async t => {
    const h = fixture(inactive); t.after(h.stop); await settle()
    assert.equal(h.searchVisible(), true)
    h.v.keyword.value = 'original-name.txt'; await vue.nextTick(); h.runTimer(); await settle()
    assert.deepEqual(h.requests.at(-1), { kb: 'one', state: inactive ? '' : 'active', kw: 'original-name.txt' })
    assert.deepEqual(h.v.options.value.map((r: { value: string }) => r.value), ['', '201'])
    h.v.chooseValue('201'); h.v.keyword.value = 'missing'; await vue.nextTick(); h.runTimer(); await settle()
    assert.deepEqual(h.v.options.value.slice(1), [{ value: '201', label: '标题 201' }])
    h.v.chooseValue(''); assert.equal(h.v.options.value.length, 1)
    h.v.keyword.value = ''; await vue.nextTick(); h.runTimer(); await settle()
    assert.equal(h.v.options.value.length, 101)
  })
}
test('stale search cannot replace options during debounce or after scope switch', async t => {
  const h = fixture(false); t.after(h.stop); await settle()
  h.v.keyword.value = 'slow'; await vue.nextTick(); h.runTimer()
  h.v.keyword.value = 'missing'; await vue.nextTick(); h.finish(); await settle()
  assert.equal(h.v.loading.value, true)
  h.runTimer(); await settle(); assert.equal(h.v.options.value.length, 1)
  h.v.keyword.value = 'slow'; await vue.nextTick(); h.runTimer()
  h.props.kb = 'two'; await settle(); h.finish(); await settle()
  assert.equal(h.v.keyword.value, ''); assert.equal(h.v.options.value.length, 101)
})
test('small library retains complete local select without remote search input', async t => {
  const h = fixture(false, 105); t.after(h.stop); await settle()
  assert.equal(h.searchVisible(), false); assert.equal(h.v.options.value.length, 105)
})

test('clearing the library while a search runs drops results and stops loading', async t => {
  const h = fixture(false); t.after(h.stop); await settle()
  h.v.keyword.value = 'slow'; await vue.nextTick(); h.runTimer()
  h.props.kb = ''; await settle()
  assert.equal(h.v.loading.value, false); assert.equal(h.v.options.value.length, 1)
  h.finish(); await settle()
  assert.equal(h.v.loading.value, false); assert.equal(h.v.options.value.length, 1)
})
