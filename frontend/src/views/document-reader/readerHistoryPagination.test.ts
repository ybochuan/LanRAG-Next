import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import type { FamilyReplacement } from '../../api/families'
import * as model from './model'

const source = parse(readFileSync(new URL('./ReaderHistory.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
const script = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText
const settle = () => new Promise<void>(resolve => setImmediate(resolve))

const row = (index: number, family = 'family-a'): FamilyReplacement => ({
  id: `row-${index}`, business_family_id: family, family_revision: index,
  old_document_id: `old-${index}`, new_document_id: `new-${index}`, old_version_node_id: `old-version-${index}`,
  effective_at: '2026-01-01', revision: 1, status: 'applied',
})
const first = Array.from({ length: 20 }, (_, index) => row(index + 1))
const visibleTitles = (ids: string[]) => new Map(ids.map(id => [id, `Verified ${id}`]))

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(yes => { resolve = yes })
  return { promise, resolve }
}

class ReaderError extends Error {
  constructor(readonly code: string) { super(code) }
}

function history(t: TestContext, next: () => Promise<FamilyReplacement[]>, verify = async (_kb: string, ids: string[]) => visibleTitles(ids)) {
  const scope = vue.effectScope()
  t.after(() => scope.stop())
  const props = vue.reactive({ doc: { kb: 'library-a', id: 'source' }, mode: 'history' })
  const session = vue.reactive({ scope: 'account-a' })
  let family = 'family-a'
  const pages: Array<[string, string, number]> = []
  const modules: Record<string, unknown> = {
    vue, './model': model,
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: vue.ref('en-US') }) },
    '@/api/modelSupervisor': { isPackagedDesktop: () => true },
    '@/stores/documentReader': { useDocumentReaderStore: () => session },
    '@/api/lifecycle': { documentDetail: async () => ({ business_family: { id: family } }) },
    '@/api/families': {
      workspace: async (_kb: string, id: string) => ({ family: { business_family_id: id, label: id } }),
      replacements: async (kb: string, id: string, page: number) => {
        pages.push([kb, id, page])
        if (page === 1) return kb === 'library-a' ? first : []
        return next()
      },
    },
    '@/api/lineage': {}, '../business/model': {}, '../lineage/model': {},
    './readerApi': {
      ReaderError, readerMetadata: async () => ({}), readerTitles: verify,
      readerError: (reason: unknown) => reason instanceof ReaderError ? reason.code : 'unavailable',
    },
  }
  const require = (id: string) => {
    assert.ok(id in modules, `Unexpected import: ${id}`)
    return modules[id]
  }
  const state = scope.run(() => new Function('require', 'exports', 'defineProps', 'defineEmits', `${script}
return { steps, moreReplacements,
  label: typeof replacementTitle === 'function' ? replacementTitle : undefined,
  loadMore: typeof loadMoreReplacements === 'function' ? loadMoreReplacements : undefined,
  pageError: typeof replacementError === 'undefined' ? undefined : replacementError,
};`)(require, {}, () => props, () => () => {})) as {
    label: (row: FamilyReplacement) => string
    steps: vue.ComputedRef<FamilyReplacement[]>
    moreReplacements: vue.Ref<boolean>
    loadMore: () => Promise<void>
    pageError: vue.Ref<string | undefined>
  }
  return { props, session, pages, state, setFamily: (id: string) => { family = id } }
}

test('opens with one page and appends only distinct, title-verified records on demand', async t => {
  const pending = deferred<FamilyReplacement[]>()
  const fixture = history(t, () => pending.promise, async (_kb, ids) =>
    visibleTitles(ids.filter(id => id !== 'old-1' || !ids.includes('old-21'))))
  await settle()
  assert.deepEqual(fixture.pages.map(call => call[2]), [1])
  assert.equal(fixture.state.steps.value.length, 20)
  assert.equal(fixture.state.moreReplacements.value, true)
  const load = fixture.state.loadMore()
  void fixture.state.loadMore()
  await settle()
  assert.deepEqual(fixture.pages.map(call => call[2]), [1, 2])
  pending.resolve([first[19], row(21), row(21), { ...row(22), old_document_id: 'old-1' }])
  await load
  assert.deepEqual(fixture.state.steps.value.map(step => step.id), [...first, row(21)].map(step => step.id))
  assert.equal(fixture.state.label(fixture.state.steps.value[20]), 'Verified old-21 → Verified new-21')
  assert.equal(fixture.state.moreReplacements.value, false)
})

test('a full page permits another explicit request and an empty page ends paging', async t => {
  let calls = 0
  const fixture = history(t, async () => ++calls === 1 ? Array.from({ length: 20 }, (_, index) => row(index + 21)) : [])
  await settle()
  await fixture.state.loadMore()
  assert.equal(fixture.state.steps.value.length, 40)
  assert.equal(fixture.state.moreReplacements.value, true)
  await fixture.state.loadMore()
  await fixture.state.loadMore()
  assert.deepEqual(fixture.pages.map(call => call[2]), [1, 2, 3])
  assert.equal(fixture.state.steps.value.length, 40)
  assert.equal(fixture.state.moreReplacements.value, false)
})

test('a locked next page keeps the current rows and can retry the same page', async t => {
  let attempt = 0
  const fixture = history(t, async () => {
    if (++attempt === 1) throw new Error('database is locked')
    return [row(21)]
  })
  await settle()
  await fixture.state.loadMore()
  assert.equal(fixture.state.pageError.value, 'unavailable')
  assert.equal(fixture.state.steps.value.length, 20)
  assert.equal(fixture.state.moreReplacements.value, true)
  await fixture.state.loadMore()
  assert.deepEqual(fixture.pages.map(call => call[2]), [1, 2, 2])
  assert.equal(fixture.state.pageError.value, undefined)
  assert.equal(fixture.state.steps.value.length, 21)
})

test('a response containing a different family is rejected before title lookup', async t => {
  const verified: string[] = []
  const fixture = history(t, async () => [row(21), row(22, 'family-b')], async (_kb, ids) => {
    verified.push(...ids)
    return visibleTitles(ids)
  })
  await settle()
  await fixture.state.loadMore()
  assert.equal(fixture.state.pageError.value, 'stale')
  assert.equal(fixture.state.steps.value.length, 20)
  assert.ok(!verified.includes('old-21') && !verified.includes('old-22'))
})

test('a changed document family invalidates paging before the next page is fetched', async t => {
  const fixture = history(t, async () => [row(21)])
  await settle()
  fixture.setFamily('family-b')
  await fixture.state.loadMore()
  assert.equal(fixture.state.pageError.value, 'stale')
  assert.deepEqual(fixture.pages.map(call => call[2]), [1])
  assert.equal(fixture.state.steps.value.length, 20)
})

test('a scope change discards page titles already in flight', async t => {
  const pending = deferred<Map<string, string>>()
  const reached = deferred<void>()
  const fixture = history(t, async () => [row(21)], async (_kb, ids) => {
    if (ids.includes('old-21')) {
      reached.resolve()
      return pending.promise
    }
    return visibleTitles(ids)
  })
  await settle()
  const load = fixture.state.loadMore()
  await reached.promise
  fixture.session.scope = 'account-b'
  fixture.props.doc = { kb: 'library-b', id: 'new-source' }
  await settle()
  pending.resolve(visibleTitles(['old-21', 'new-21']))
  await load
  assert.deepEqual(fixture.state.steps.value, [])
  assert.equal(fixture.state.pageError.value, undefined)
  assert.equal(fixture.state.moreReplacements.value, false)
})
