import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { setImmediate as tick } from 'node:timers/promises'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import * as businessModel from '../business/model'
import * as model from './model'

const source = parse(readFileSync(new URL('./SupplementEditor.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } })
const declaration = (kb: string) => ({ supplements: { revision: 3, parents: [kb + '-old'], parent_knowledge_base_ids: [kb] } })
const rows = (id: string, total = 1) => ({ documents: [{ document_id: id, title: 'Same title' }], total })

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(fn => { resolve = fn })
  return { resolve, promise }
}

function mount(api: Record<string, unknown>, canWrite = true) {
  const scope = vue.effectScope()
  const props = vue.reactive({ kb: 'A', documentId: 'notice', canWrite, parentBusy: false, knowledgeBases: [] })
  const requests: unknown[][] = []
  const writes: { expected_revision: number; parents: string[]; parent_knowledge_base_ids: string[] }[] = []
  let unmount = () => {}
  const modules: Record<string, unknown> = {
    vue: { ...vue, onBeforeUnmount(fn: () => void) { unmount = fn } },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/api/business': { documentTitle: async () => 'Same title' },
    '../business/model': businessModel,
    './model': model,
    '@/api/lifecycle': {
      supplements: async () => declaration('B'),
      overview: async (kb: string, ...args: unknown[]) => { requests.push([kb, ...args]); return rows(kb + '-new') },
      saveSupplements: async (kb: string, id: string, body: typeof writes[number]) => {
        assert.equal(kb, 'A')
        assert.equal(id, 'notice')
        writes.push(body)
        return declaration('B')
      },
      ...api,
    },
  }
  const state = scope.run(() => new Function('exports', 'require', 'defineProps', 'defineEmits', outputText +
    ';return {parentKB,filtered,selected,query,page,total,save,reload,loadCandidates,candidateError,candidateBusy,conflict};')(
    {}, (id: string) => modules[id], () => props, () => () => {},
  ))
  return { props, state, requests, writes, stop() { unmount(); scope.stop() } }
}

test('a notice in A waits for its declared KB B before offering parent choices and saving pairs', async t => {
  const pending = deferred<ReturnType<typeof declaration>>()
  const app = mount({ supplements: () => pending.promise })
  t.after(app.stop)
  await tick()
  assert.deepEqual(app.requests, [])
  pending.resolve(declaration('B'))
  await tick()
  const s = app.state
  assert.equal(s.parentKB.value, 'B')
  assert.deepEqual(app.requests, [['B', 1, 'active', '', 100]])
  assert.equal(s.filtered.value[0].document_id, 'B-new')
  s.selected.value = [...s.selected.value, s.filtered.value[0].key]
  s.parentKB.value = 'A'
  await tick()
  // An event from the previous render must never relabel a document to another KB.
  s.selected.value = [...s.selected.value, 'A\u0000B-new']
  s.selected.value = [...s.selected.value, s.filtered.value[0].key]
  await s.save()
  assert.equal(app.writes.length, 1)
  assert.deepEqual(app.writes[0].parents, ['A-new', 'B-new', 'B-old'])
  assert.deepEqual(app.writes[0].parent_knowledge_base_ids, ['A', 'B', 'B'])
  assert.equal(app.writes[0].expected_revision, 3)
})

test('reload discards an older candidate response even when the old KB returns last', async t => {
  let kb = 'A'
  const late = deferred<ReturnType<typeof rows>>()
  const app = mount({ supplements: async () => declaration(kb), overview: (source: string) => source === 'A' ? late.promise : rows('B-new') })
  t.after(app.stop)
  await tick()
  kb = 'B'
  await app.state.reload()
  await tick()
  late.resolve(rows('A-new'))
  await tick()
  assert.equal(app.state.parentKB.value, 'B')
  assert.equal(app.state.filtered.value[0]?.document_id, 'B-new')
})

test('large KB search supports subsequent pages, preserving choices and discarding old searches', async t => {
  const calls: unknown[][] = []
  const late = deferred<ReturnType<typeof rows>>()
  const app = mount({ overview: async (kb: string, page: number, _state: string, q: string, size: number) => {
    calls.push([kb, page, q, size])
    if (kb === 'A') return rows('A-new')
    if (!q) return rows('B-new', 310)
    return page === 2 ? late.promise : rows('B-match', 60)
  } })
  t.after(app.stop)
  await tick()
  const s = app.state
  s.query.value = 'Same'
  await new Promise(resolve => setTimeout(resolve, 390))
  assert.equal(s.total.value, 60)
  s.selected.value = [...s.selected.value, s.filtered.value[0].key]
  void s.loadCandidates(2)
  await tick()
  assert.deepEqual(calls.at(-1), ['B', 2, 'Same', 50])
  s.parentKB.value = 'A'
  await tick()
  late.resolve(rows('B-late', 60))
  await tick()
  assert.equal(s.page.value, 1)
  assert.equal(s.query.value, '')
  assert.equal(s.filtered.value[0].document_id, 'A-new')
  await s.save()
  assert.deepEqual(app.writes[0].parents, ['B-match', 'B-old'])
  assert.deepEqual(app.writes[0].parent_knowledge_base_ids, ['B', 'B'])
})

test('read-only editors skip candidate requests; a 409 blocks another save until reload', async t => {
  let attempts = 0
  const app = mount({ saveSupplements: async () => { attempts++; throw { $httpStatus: 409 } } }, false)
  t.after(app.stop)
  await tick()
  await app.state.save()
  assert.equal(attempts, 0)
  assert.deepEqual(app.requests, [])
  app.props.canWrite = true
  await tick()
  assert.equal(app.requests.length, 1)
  await app.state.save()
  assert.equal(app.state.conflict.value, true)
  await app.state.save()
  assert.equal(attempts, 1)
  await app.state.reload()
  assert.equal(app.state.conflict.value, false)
})

test('typing a search while the initial large-KB request is pending queries that KB, not just its first page', async t => {
  const initial = deferred<ReturnType<typeof rows>>()
  const calls: unknown[][] = []
  const app = mount({ overview: (kb: string, page: number, _state: string, q: string) => {
    calls.push([kb, page, q])
    return q ? rows('B-outside-first-page') : initial.promise
  } })
  t.after(app.stop)
  await tick()
  app.state.query.value = 'outside'
  initial.resolve(rows('B-first', 501))
  await tick()
  assert.deepEqual(calls, [['B', 1, ''], ['B', 1, 'outside']])
  assert.equal(app.state.filtered.value[0]?.document_id, 'B-outside-first-page')
})

test('a candidate fetch failure after switching KB cannot show or add an obsolete choice', async t => {
  const app = mount({ overview: async (kb: string) => {
    if (kb === 'A') throw { $httpStatus: 403 }
    return rows('B-new')
  } })
  t.after(app.stop)
  await tick()
  const s = app.state
  const oldKey = s.filtered.value[0].key
  s.parentKB.value = 'A'
  await tick()
  assert.equal(s.candidateBusy.value, false)
  assert.equal(s.candidateError.value, 'workbench.errors.readOnly')
  assert.equal(s.filtered.value.length, 0)
  s.selected.value = [...s.selected.value, oldKey]
  await s.save()
  assert.deepEqual(app.writes[0].parents, ['B-old'])
  assert.deepEqual(app.writes[0].parent_knowledge_base_ids, ['B'])
})
