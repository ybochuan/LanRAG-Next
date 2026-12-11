import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'

const { descriptor } = parse(readFileSync(new URL('./AttachmentWorkbench.vue', import.meta.url), 'utf8'))
const code = ts.transpileModule(descriptor.scriptSetup!.content, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText
const turn = () => new Promise<void>(resolve => setImmediate(resolve))
const item = (parse_status: string, extra: Record<string, unknown> = {}) => ({
  id: 'child', relation_id: 'r1', state: 'current', managed: true, parse_status, title: 'Title', ...extra,
})
const result = (items: ReturnType<typeof item>[], parent_id = 'parent') => ({
  items, parent_id, parent_version: 'version-1',
})

function mount(fetch: (kb: string, document: string) => Promise<ReturnType<typeof result>>) {
  const props = vue.reactive({ kb: 'kb', documentId: 'parent', canWrite: true })
  const doc = { hidden: false }
  const scope = vue.effectScope()
  const timers = new Map<number, () => Promise<void>>()
  const changed: string[] = []
  let dispose = () => {}
  let lastTimer = 0
  const modules: Record<string, unknown> = {
    vue: { ...vue, onBeforeUnmount(fn: () => void) { dispose = fn } },
    'vue-router': { useRouter: () => ({}) },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/api/attachmentWorkbench': { attachmentWorkbench: fetch },
    '@/api/relatedAttachments': {},
    '@/stores/auth': { useAuthStore: () => ({ effectiveTenantId: 'tenant' }) },
    '../business/model': {},
  }
  const state = scope.run(() => new Function(
    'exports', 'require', 'defineProps', 'defineEmits', 'defineExpose', 'setTimeout', 'clearTimeout', 'document',
    code + ';return { view, reload }',
  )(
    {}, (key: string) => modules[key] ?? {}, () => props,
    () => (name: string) => { if (name === 'changed') changed.push(props.documentId) },
    () => {}, (fn: () => Promise<void>, delay: number) => {
      assert.equal(delay, 3000)
      timers.set(++lastTimer, fn)
      return lastTimer
    }, (id: number) => timers.delete(id), doc,
  ))
  async function poll() {
    assert.equal(timers.size, 1)
    const [id, fn] = [...timers][0]!
    timers.delete(id)
    await fn()
  }
  return { state, props, doc, timers, changed, poll, stop: () => { dispose(); scope.stop() } }
}

test('intermediate parsing stays in the panel; a terminal result refreshes the overview once', async t => {
  let status = 'pending'
  let reads = 0
  const f = mount(async () => { reads++; return result([item(status)]) })
  t.after(f.stop)
  await turn()
  for (const next of ['processing', 'processing', 'finalizing']) {
    status = next
    await f.poll()
    assert.equal(f.state.view.value.items[0].parse_status, next)
    assert.deepEqual(f.changed, [])
  }
  status = 'completed'
  await f.poll()
  assert.deepEqual(f.changed, ['parent'])
  assert.equal(f.timers.size, 0)
  assert.equal(reads, 5)
})

test('title and ownership changes refresh the overview despite intermediate progress; failure also refreshes', async t => {
  let rows = [item('pending')]
  const f = mount(async () => result(rows))
  t.after(f.stop)
  await turn()
  rows = [item('processing', { title: 'New verified title' })]
  await f.poll()
  rows = [item('finalizing', { title: 'New verified title', relation_id: 'r2' })]
  await f.poll()
  rows = [item('failed', { title: 'New verified title', relation_id: 'r2' })]
  await f.poll()
  assert.deepEqual(f.changed, ['parent', 'parent', 'parent'])
  assert.equal(f.timers.size, 0)
})

test('hidden window skips background reads; stale results after a scope switch cannot refresh the new overview', async t => {
  let reads = 0
  let resolveOld!: (reply: ReturnType<typeof result>) => void
  const f = mount(async (_kb, document) => {
    reads++
    if (document === 'next') return result([item('completed')], 'next')
    if (reads === 1) return result([item('pending')])
    return new Promise(resolve => { resolveOld = resolve })
  })
  t.after(f.stop)
  await turn()
  f.doc.hidden = true
  await f.poll()
  assert.equal(reads, 1)
  f.doc.hidden = false
  const pending = f.poll()
  f.props.documentId = 'next'
  await turn()
  resolveOld(result([item('failed')]))
  await pending
  assert.equal(f.state.view.value.parent_id, 'next')
  assert.deepEqual(f.changed, [])
  assert.equal(f.timers.size, 0)
})

test('an explicit write reload still notifies the overview even when attachment rows are unchanged', async t => {
  const f = mount(async () => result([item('processing')]))
  t.after(f.stop)
  await turn()
  await f.state.reload()
  assert.deepEqual(f.changed, ['parent'])
  assert.equal(f.timers.size, 1)
})
