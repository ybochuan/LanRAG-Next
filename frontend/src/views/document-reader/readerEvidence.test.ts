import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import * as model from './model'
import * as filePreview from '../../utils/filePreview'
import type * as readerApi from './readerApi'
import * as governanceDisplay from '../../utils/governanceDisplay'
import * as tagDisplay from '../../utils/tagDisplay'
import * as readerRelations from './readerRelations'
import * as readerLayout from './readerLayout'
import { relationSentence } from '../business/model'

const currentDoc = { kb: 'library', id: 'parent' }
const metadata = { id: 'parent', knowledge_base_id: 'library', file_name: 'parent.pdf', file_type: 'pdf', type: 'file', file_hash: 'parent-hash' }
const child = { id: 'child', relation_id: 'relation', relation_type: 'attachment_of', state: 'current', revision: 1, file_hash: 'child-hash' }
const workbench = { parent_id: 'parent', parent_version: 'parent-hash', items: [child] }
const attachmentTitles = new Map([['child', 'Child']])
const nextTask = () => new Promise<void>(resolve => setImmediate(resolve))

function compile(source: string) {
  return ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
}

function moduleLoader(modules: Record<string, unknown>) {
  return (id: string) => {
    assert.ok(id in modules, `Unexpected import: ${id}`)
    return modules[id]
  }
}

function loadReaderAPI(native: () => Promise<unknown>, get: (url: string, config: { adapter?: string; responseType?: string }) => Promise<unknown>) {
  const code = compile(readFileSync(new URL('./readerApi.ts', import.meta.url), 'utf8'))
  const exports = {}
  new Function('require', 'exports', code)(moduleLoader({
    '@/api/knowledge-base': { getKnowledgeDetails: native },
    '@/api/business': {},
    '@/utils/request': { get },
    '@/utils/filePreview': filePreview,
    '../business/model': { httpStatus: (error: { $httpStatus?: number }) => error?.$httpStatus },
  }), exports)
  return exports as typeof readerApi
}

function runComponent<T>(name: string, exposed: string, props: object, modules: Record<string, unknown>) {
  const source = parse(readFileSync(new URL(`./${name}.vue`, import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const code = compile(source)
  const scope = vue.effectScope()
  const session = vue.reactive({ scope: 'tenant-A' })
  const events: unknown[][] = []
  const require = moduleLoader({
    vue, './model': model, './readerLayout': readerLayout,
    '@/api/modelSupervisor': { isPackagedDesktop: () => false },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: vue.ref('en-US') }) },
    '@/stores/documentReader': { useDocumentReaderStore: () => session },
    ...modules,
  })
  const state = scope.run(() => new Function('require', 'exports', 'defineProps', 'defineEmits', `${code}
return { ${exposed} };`)(
    require, {}, () => props, () => (...args: unknown[]) => events.push(args),
  )) as T
  return { scope, session, state, events }
}

function attachments(t: TestContext, doc: model.ReaderDocument, list: () => Promise<unknown>) {
  const api = loadReaderAPI(async () => ({ success: true, data: metadata }), async () => new Blob())
  const result = runComponent<{ select: (item: typeof child, compare: boolean) => Promise<void>; error: vue.Ref<string>; items: vue.Ref<unknown[]> }>(
    'ReaderAttachments', 'select, error, items', { doc }, {
      '@/api/attachmentWorkbench': { attachmentWorkbench: list },
      './readerApi': { ...api, readerTitles: async () => attachmentTitles, readerMetadata: async ({ id }: model.ReaderDocument) =>
        id === 'parent' ? metadata : { id, file_hash: 'child-hash' } },
    },
  )
  t.after(() => result.scope.stop())
  return result
}

test('fixed evidence never asks native metadata or preview for current bytes', async () => {
  const unexpected = async () => assert.fail('fixed evidence attempted a native document request')
  const api = loadReaderAPI(unexpected, unexpected)
  const signal = new AbortController().signal
  await assert.rejects(api.readCurrentFile({ ...currentDoc, version: 'observed-node' }, signal), { code: 'unverified' })
  await assert.rejects(api.readCurrentFile({ ...currentDoc, kind: 'correction' }, signal), { code: 'unverified' })
})

test('a fixed policy route does not read the current policy after publication', async () => {
  let previews = 0
  const api = loadReaderAPI(async () => ({ success: true, data: {
    id: 'policy-b', knowledge_base_id: 'library', type: 'file', file_name: 'policy.txt', file_hash: 'policy-v2',
  } }), async () => { previews++; return new Blob(['policy-v2']) })
  const signal = new AbortController().signal
  const latest = { kb: 'library', id: 'policy-b' }
  assert.equal(await (await api.readCurrentFile(latest, signal)).blob.text(), 'policy-v2')
  const route = model.readerRoute({ kb: 'library', id: 'notice-a', version: 'notice-v1' }, { ...latest, version: 'policy-v1' })
  const fixed = model.readerIntent(route.query as Parameters<typeof model.readerIntent>[0])!.right!
  assert.equal(fixed.version, 'policy-v1')
  await assert.rejects(api.readCurrentFile(fixed, signal), { code: 'unverified' })
  assert.equal(previews, 1)
})

test('relation shortcut reads current IDs, and its record link follows the displayed document', async t => {
  const route = vue.reactive({ query: { kb: 'library', doc: 'notice-a' } })
  const navigations: unknown[] = []
  const row = { knowledge_base_id: 'library', document_id: 'policy-b', edge_type: 'supplements', direction: 'outgoing', confidence: 1, relation_id: 'relation-1' }
  let rows = [row]
  let delay = false
  let reads = 0
  let release!: (value: typeof rows) => void
  const api = loadReaderAPI(async () => ({}), async () => ({}))
  const result = runComponent<{
    groupedRelations: vue.ComputedRef<ReturnType<typeof readerRelations.groupReaderRelations>>
    openRelation: (item: readerRelations.VerifiedRelation, action: boolean | 'evidence') => Promise<void>
    openRelationRecords: () => void
  }>('DocumentReaderView', 'groupedRelations, openRelation, openRelationRecords: typeof openRelationRecords === "undefined" ? undefined : openRelationRecords', {}, {
    vue: { ...vue, onMounted() {}, onBeforeUnmount() {} },
    'vue-router': { useRoute: () => route, useRouter: () => ({ options: { history: { state: {} } },
      replace: (location: unknown) => navigations.push(location), push: (location: unknown) => navigations.push(location),
    }) },
    'tdesign-vue-next': {}, '@/api/knowledge-base': {}, '@/utils/desktopDownload': {},
    '@/api/business': { related: async (_kb: string, doc: string) => {
      reads++
      if (doc !== 'notice-a') throw { $httpStatus: 409 }
      return delay ? new Promise(resolve => { release = resolve }) : rows
    } },
    '@/stores/auth': { useAuthStore: () => ({ isLoggedIn: true, effectiveTenantId: 7 }) },
    '@/stores/documentReader': { useDocumentReaderStore: () => ({ scope: 'tenant-a', visit() {} }) },
    '@/utils/request': { get: async () => ({ success: true, data: [] }) },
    '../business/model': { relationSentence }, './useReaderQuickAnswer': { useReaderQuickAnswer: () => ({}) },
    './readerPicker': { useReaderPickerFiles: () => ({}) }, './readerRelations': readerRelations,
    './readerApi': { ...api, readerMetadata: async ({ id }: model.ReaderDocument) => ({ id, title: id }),
      readerTitles: async () => new Map([['policy-b', 'Policy B']]) },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  const rendered = result.state.groupedRelations.value[0].documents[0].edges[0]
  await result.state.openRelation(rendered, true)
  const query = (navigations.pop() as { query: Record<string, string> }).query
  assert.equal(query.doc, 'notice-a')
  assert.equal(query.compare, 'policy-b')
  assert.equal(query.version, undefined)
  assert.equal(query.compareVersion, undefined)

  const readBeforeCompare = reads
  Object.assign(route.query, { compare: 'policy-b' })
  await nextTask()
  assert.equal(reads, readBeforeCompare, 'pane B must not fetch or retarget pane A relations')
  assert.equal(result.state.groupedRelations.value[0].documents[0].edges[0].key, rendered.key)

  await result.state.openRelation(rendered, 'evidence')
  assert.deepEqual(navigations.pop(), { name: 'documents', query: {
    kb: 'library', view: 'associations', relationEndpoint: 'notice-a', record: 'relation-1',
  } })

  delay = true
  const previous = result.state.openRelation(rendered, false)
  route.query = { kb: 'library', doc: 'other' }
  assert.equal(result.state.groupedRelations.value.length, 0)
  release(rows); await previous; await nextTask()
  assert.deepEqual(navigations, [])
  assert.equal(result.state.groupedRelations.value.length, 0)
  result.state.openRelationRecords()
  assert.deepEqual(navigations.pop(), { name: 'documents', query: { kb: 'library', view: 'associations', relationEndpoint: 'other' } })

  delay = false
  route.query = { kb: 'library', doc: 'notice-a' }; await nextTask()
  rows = []
  await result.state.openRelation(result.state.groupedRelations.value[0].documents[0].edges[0], 'evidence')
  assert.deepEqual(navigations, [])
  assert.deepEqual(result.state.groupedRelations.value, [])
})

test('relation sidebar changes owner only on explicit wide selection and fences B requests', async t => {
  const route = vue.reactive({ query: { kb: 'library', doc: 'notice-a', compare: undefined as string | undefined,
    compareVersion: undefined as string | undefined }, fullPath: '/reader' })
  const requests: string[] = []
  const navigations: unknown[] = []
  const edge = (document_id: string, relation_id: string) => ({ knowledge_base_id: 'library', document_id, edge_type: 'cites', direction: 'incoming', confidence: 1, relation_id })
  const rowsA = [edge('policy-b', 'a-record')]
  const rowsB = [edge('notice-a', 'b-a-record'), edge('policy-c', 'b-c-record')]
  let deferB = false
  let releaseB!: (rows: typeof rowsB) => void
  const api = loadReaderAPI(async () => ({}), async () => ({}))
  const result = runComponent<{
    relationSide: vue.Ref<'A' | 'B'>; activeSide: vue.Ref<'A' | 'B'>; narrow: vue.Ref<boolean>; panel: vue.Ref<string>
    groupedRelations: vue.ComputedRef<ReturnType<typeof readerRelations.groupReaderRelations>>
    openRelation(item: readerRelations.VerifiedRelation, action: boolean | 'evidence'): Promise<void>
    openRelationRecords(): void
    onQuestionAction(action: { value: string }): Promise<void>
  }>('DocumentReaderView', 'relationSide, activeSide, narrow, panel, groupedRelations, openRelation, openRelationRecords, onQuestionAction', {}, {
    vue: { ...vue, onMounted() {}, onBeforeUnmount() {} },
    'vue-router': { useRoute: () => route, useRouter: () => ({ options: { history: { state: {} } },
      replace: (location: unknown) => navigations.push(location), push: (location: unknown) => navigations.push(location),
    }) },
    'tdesign-vue-next': {}, '@/api/knowledge-base': {}, '@/utils/desktopDownload': {},
    '@/api/business': { related: async (kb: string, doc: string) => {
      requests.push(kb + '/' + doc)
      if (doc === 'policy-b') return deferB ? new Promise(resolve => { releaseB = resolve }) : rowsB
      return rowsA
    } },
    '@/stores/auth': { useAuthStore: () => ({ isLoggedIn: true, effectiveTenantId: 7 }) },
    '@/stores/documentReader': { useDocumentReaderStore: () => ({ scope: 'tenant-a', visit() {} }) },
    '@/utils/request': { get: async () => ({ success: true, data: [] }) },
    '../business/model': { relationSentence }, './useReaderQuickAnswer': { useReaderQuickAnswer: () => ({}) },
    './readerPicker': { useReaderPickerFiles: () => ({}) }, './readerRelations': readerRelations,
    './readerApi': { ...api, readerMetadata: async ({ id }: model.ReaderDocument) => ({ id, title: id }),
      readerTitles: async (_kb: string, ids: string[]) => new Map(ids.map(id => [id, id])) },
  })
  t.after(() => result.scope.stop())
  const state = result.state
  const shown = () => state.groupedRelations.value.flatMap(group => group.documents.flatMap(doc => doc.edges))
  await nextTask()
  assert.deepEqual(requests, ['library/notice-a'])
  await state.onQuestionAction({ value: 'exception_to' })
  assert.deepEqual(navigations.pop(), { name: 'documents', query: {
    kb: 'library', view: 'associations', relationEndpoint: 'notice-a', relationType: 'exception_to',
  } })
  route.query.compare = 'policy-b'
  state.activeSide.value = 'B'
  await nextTask()
  assert.equal(state.relationSide.value, 'A')
  await state.onQuestionAction({ value: 'conflicts_with' })
  assert.deepEqual(navigations.pop(), { name: 'documents', query: {
    kb: 'library', view: 'associations', relationEndpoint: 'policy-b', relationType: 'conflicts_with',
  } })
  assert.deepEqual(requests, ['library/notice-a'])

  deferB = true
  state.relationSide.value = 'B'
  await nextTask()
  assert.equal(shown().length, 0)
  assert.equal(requests.at(-1), 'library/policy-b')
  state.relationSide.value = 'A'
  releaseB(rowsB)
  await nextTask()
  assert.deepEqual(shown().map(item => item.row.relation_id), ['a-record'])

  deferB = false
  state.relationSide.value = 'B'
  await nextTask()
  const [toA, toC] = shown()
  assert.equal(toC.row.relation_id, 'b-c-record')
  await state.openRelation(toA, true)
  assert.equal(state.activeSide.value, 'A')
  assert.equal(navigations.length, 0, 'same comparison pair is not rebuilt')
  assert.equal(state.relationSide.value, 'B')
  await state.openRelation(toC, 'evidence')
  assert.deepEqual(navigations.pop(), { name: 'documents', query: {
    kb: 'library', view: 'associations', relationEndpoint: 'policy-b', record: 'b-c-record',
  } })
  state.openRelationRecords()
  assert.deepEqual(navigations.pop(), { name: 'documents', query: {
    kb: 'library', view: 'associations', relationEndpoint: 'policy-b',
  } })
  await state.openRelation(toC, true)
  const comparison = (navigations.pop() as {query: Record<string, unknown>}).query
  assert.equal(comparison.doc, 'policy-b')
  assert.equal(comparison.compare, 'policy-c')

  state.narrow.value = true
  assert.equal(state.relationSide.value, 'A')
  state.narrow.value = false
  assert.equal(state.relationSide.value, 'A', 're-expansion does not revive B')
  route.query.compareVersion = 'fixed-old'
  await nextTask()
  const reads = requests.length
  state.relationSide.value = 'B'
  await nextTask()
  assert.equal(requests.length, reads, 'fixed B never fetches current B relationships')
  state.activeSide.value = 'B'
  await state.onQuestionAction({ value: 'exception_to' })
  assert.equal(navigations.length, 0, 'a historical pane must not open a current document clause query')
  assert.equal(shown().length, 0)
  state.panel.value = 'history'
  assert.equal(state.relationSide.value, 'A')
})

test('ordinary viewing checks metadata before and after fetching the authenticated preview', async () => {
  const calls: string[] = []
  const blob = new Blob(['ordinary'])
  let after = metadata
  const api = loadReaderAPI(async () => {
    calls.push('metadata')
    return { success: true, data: calls.length === 1 ? metadata : after }
  }, async () => { calls.push('preview'); return blob })
  const signal = new AbortController().signal
  assert.equal((await api.readCurrentFile(currentDoc, signal)).blob, blob)
  assert.deepEqual(calls, ['metadata', 'preview', 'metadata'])
  calls.length = 0
  after = { ...metadata, file_hash: 'replacement' }
  await assert.rejects(api.readCurrentFile(currentDoc, signal), { code: 'changed' })
})

test('DOCX preview reads the authenticated stream and rejects a known oversize before fetching', async () => {
  const docx = { ...metadata, file_type: 'docx', file_name: 'current.docx', file_size: 3 }
  let current = docx
  let requests = 0
  const api = loadReaderAPI(async () => ({ success: true, data: current }), async (url, config) => {
    requests++
    assert.equal(url, '/api/v1/knowledge/parent/preview')
    assert.equal(config.adapter, 'fetch')
    assert.equal(config.responseType, 'stream')
    return new Response('abc').body
  })
  const signal = new AbortController().signal
  assert.equal(await (await api.readCurrentFile(currentDoc, signal)).blob.text(), 'abc')
  current = { ...docx, file_size: 50 * 1024 * 1024 + 1 }
  await assert.rejects(api.readCurrentFile(currentDoc, signal), { code: 'tooLarge' })
  assert.equal(requests, 1)
})

test('DOCX preview cancels an oversized stream with no metadata size', async () => {
  const docx = { ...metadata, file_type: 'docx', file_name: 'current.docx' }
  const chunk = new Uint8Array(1024 * 1024)
  let canceled = false
  let metadataReads = 0
  const api = loadReaderAPI(async () => {
    metadataReads++
    return { success: true, data: docx }
  }, async () => new ReadableStream({
    pull: controller => controller.enqueue(chunk),
    cancel: () => { canceled = true },
  }))
  await assert.rejects(api.readCurrentFile(currentDoc, new AbortController().signal), { code: 'tooLarge' })
  assert.equal(canceled, true)
  assert.equal(metadataReads, 1)
})

test('fixed records never request the current attachment list', async t => {
  let calls = 0
  const { state } = attachments(t, { ...currentDoc, version: 'observed-node' }, async () => { calls++; return workbench })
  await nextTask()
  assert.equal(calls, 0)
  assert.deepEqual(state.items.value, [])
})

test('an attachment document shows its parent attachment family instead of failing closed', async t => {
  const childDoc = { kb: 'library', id: 'child' }
  const childMetadata = { id: 'child', knowledge_base_id: 'library', title: 'Child', file_name: 'child.pdf', file_type: 'pdf', type: 'file', file_hash: 'child-hash' }
  const parentMetadata = { id: 'parent', knowledge_base_id: 'library', title: 'Parent', file_name: 'parent.pdf', file_type: 'pdf', type: 'file', file_hash: 'parent-hash' }
  const sibling = { id: 'sibling', relation_id: 'relation-2', relation_type: 'attachment_of', state: 'current', revision: 1, file_hash: 'sibling-hash' }
  const response = { parent_id: 'parent', parent_version: 'parent-hash', parent_file_name: 'parent.pdf', items: [child, sibling] }
  const api = loadReaderAPI(async () => ({ success: true, data: childMetadata }), async () => new Blob())
  const result = runComponent<{ items: vue.Ref<{ id: string }[]>; error: vue.Ref<string>; parentTitle: vue.Ref<string> }>('ReaderAttachments', 'items, error, parentTitle', { doc: childDoc }, {
    '@/api/attachmentWorkbench': { attachmentWorkbench: async () => response },
    './readerApi': { ...api, readerTitles: async () => new Map([['sibling', 'Sibling']]), readerMetadata: async ({ id }: model.ReaderDocument) => id === 'parent' ? parentMetadata : childMetadata },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  assert.deepEqual(result.state.items.value.map(item => item.id), ['sibling'])
  assert.equal(result.state.error.value, undefined)
  assert.equal(result.state.parentTitle.value, 'Parent')
})

test('an attachment document refuses a parent redirect that omits the current document', async t => {
  const childDoc = { kb: 'library', id: 'child' }
  const childMetadata = { id: 'child', knowledge_base_id: 'library', file_name: 'child.pdf', file_type: 'pdf', type: 'file', file_hash: 'child-hash' }
  const response = { parent_id: 'parent', parent_version: 'parent-hash', items: [{ ...child, id: 'sibling' }] }
  const api = loadReaderAPI(async () => ({ success: true, data: childMetadata }), async () => new Blob())
  const result = runComponent<{ items: vue.Ref<unknown[]>; error: vue.Ref<string> }>('ReaderAttachments', 'items, error', { doc: childDoc }, {
    '@/api/attachmentWorkbench': { attachmentWorkbench: async () => response },
    './readerApi': { ...api, readerTitles: async () => new Map(), readerMetadata: async () => childMetadata },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  assert.equal(result.state.error.value, 'missing')
  assert.deepEqual(result.state.items.value, [])
})

test('attachment actions fail closed when a child digest changes without a revision change', async t => {
  let calls = 0
  const { state, events } = attachments(t, currentDoc, async () => ++calls === 1 ? workbench : {
    ...workbench, items: [{ ...child, file_hash: 'changed-child-hash' }],
  })
  await nextTask()
  assert.equal(state.items.value.length, 1)
  await state.select(child, false)
  assert.equal(state.error.value, 'stale')
  assert.deepEqual(events, [])
  assert.deepEqual(state.items.value, [])
})

test('a pending attachment action cannot emit after scope changes', async t => {
  let calls = 0
  let release!: (response: typeof workbench) => void
  const { state, session, events } = attachments(t, currentDoc, async () => ++calls === 2 ? new Promise(resolve => { release = resolve }) : workbench)
  await nextTask()
  const selection = state.select(child, true)
  session.scope = 'tenant-B'
  release(workbench)
  await selection
  assert.deepEqual(events, [])
})

test('ordinary history resolves the current observation before fetching ancestry', async t => {
  const calls: [string, string][] = []
  const expectRoot = 'current-observation'
  const node = { id: expectRoot, type: 'document_version', document_id: 'parent', knowledge_base_id: 'library', current: true }
  const result = runComponent<{ nodes: vue.Ref<unknown[]>; error: vue.Ref<unknown> }>('ReaderHistory', 'nodes, error', { doc: currentDoc, mode: 'history' }, {
    '@/api/lifecycle': { documentDetail: async () => ({}) },
    '@/api/families': {},
    '@/api/lineage': { loadLineageGraph: async (_kb: string, mode: string, root: string) => {
      calls.push([mode, root])
      return { mode, root_id: root, nodes: [node], edges: [] }
    } },
    '../business/model': {}, '../lineage/model': {},
    './readerApi': { readerMetadata: async () => metadata, readerTitles: async () => new Map([['parent', 'Parent']]) },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  assert.deepEqual(calls, [['relations', 'parent'], ['version-ancestry', expectRoot]])
  assert.equal(result.state.error.value, undefined)
  assert.deepEqual(result.state.nodes.value, [node])
})

test('Lite keeps recorded replacement history without fetching graph data', async t => {
  const calls: string[] = []
  const step = { id: 'replaced', business_family_id: 'fam', old_document_id: 'parent', new_document_id: 'replacement', old_version_node_id: 'old-observation', status: 'applied' }
  const result = runComponent<{ steps: vue.ComputedRef<unknown[]>; error: vue.Ref<unknown> }>('ReaderHistory', 'steps, error', { doc: { ...currentDoc, version: 'old-observation' }, mode: 'history' }, {
    '@/api/modelSupervisor': { isPackagedDesktop: () => true },
    '@/api/lifecycle': { documentDetail: async () => ({ business_family: { id: 'fam' } }) },
    '@/api/families': {
      workspace: async () => ({ family: { business_family_id: 'fam', published_document_id: 'replacement' } }),
      replacements: async () => [step],
    },
    '@/api/lineage': { loadLineageGraph: async () => { calls.push('graph'); return { nodes: [], edges: [] } } },
    '../business/model': {}, '../lineage/model': {},
    './readerApi': { readerMetadata: async () => metadata, readerTitles: async () => new Map([['parent', 'Parent'], ['replacement', 'Replacement']]) },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  assert.deepEqual(calls, [])
  assert.equal(result.state.error.value, undefined)
  assert.deepEqual(result.state.steps.value, [{ ...step, new_version_node_id: undefined }])
})

test('fixed version history reads that version directly and rejects a mismatched root', async t => {
  const calls: [string, string][] = []
  const result = runComponent<{ nodes: vue.Ref<unknown[]>; error: vue.Ref<unknown>; partialError: vue.Ref<string | undefined> }>('ReaderHistory', 'nodes, error, partialError', { doc: { ...currentDoc, version: 'version-7' }, mode: 'history' }, {
    '@/api/lifecycle': { documentDetail: async () => ({}) },
    '@/api/families': {},
    '@/api/lineage': { loadLineageGraph: async (_kb: string, mode: string, root: string) => {
      calls.push([mode, root])
      return { mode, root_id: root, nodes: [{ id: 'other', type: 'document_version', document_id: 'parent', knowledge_base_id: 'library' }], edges: [] }
    } },
    '../business/model': {}, '../lineage/model': {},
    './readerApi': { ReaderError: class ReaderError extends Error { code: string; constructor(code: string) { super(code); this.code = code } }, readerError: (reason: unknown) => (reason as { code?: string })?.code || 'unavailable', readerMetadata: async () => metadata, readerTitles: async () => new Map([['parent', 'Parent']]) },
  })
  t.after(() => result.scope.stop())
  await nextTask()
  assert.deepEqual(calls, [['version-ancestry', 'version-7']])
  assert.equal(result.state.partialError.value, 'stale')
  assert.equal(result.state.error.value, undefined)
  assert.deepEqual(result.state.nodes.value, [])
})
test('Zrimo format mapping covers office, PDF, tabular and image originals', () => {
  const api = loadReaderAPI(async () => ({ success: true, data: metadata }), async () => new Blob())
  assert.equal(api.zrimoFormat({ file_type: 'docx', file_name: 'a.bin' }), 'docx')
  assert.equal(api.zrimoFormat({ file_type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', file_name: 'a.bin' }), 'xlsx')
  assert.equal(api.zrimoFormat({ file_type: '', file_name: 'slides.pptx' }), 'pptx')
  assert.equal(api.zrimoFormat({ file_type: 'pdf', file_name: 'a.pdf' }), 'pdf')
  assert.equal(api.zrimoFormat({ file_type: 'text/csv', file_name: 'a.csv' }), 'csv')
  assert.equal(api.zrimoFormat({ file_type: 'image/jpeg', file_name: 'a.jpg' }), 'jpeg')
  assert.equal(api.zrimoFormat({ file_type: 'md', file_name: 'a.md' }), undefined)
  assert.equal(api.isZrimoReadable({ ...metadata, type: 'manual', file_type: 'docx' }), false)
})

test('Zrimo preview streams a spreadsheet through the authenticated endpoint', async () => {
  const sheet = { ...metadata, file_type: 'xlsx', file_name: 'current.xlsx', file_size: 3 }
  let metadataReads = 0
  const api = loadReaderAPI(async () => {
    metadataReads++
    return { success: true, data: sheet }
  }, async (url, config) => {
    assert.equal(url, '/api/v1/knowledge/parent/preview')
    assert.equal(config.adapter, 'fetch')
    assert.equal(config.responseType, 'stream')
    return new Response('sheet').body
  })
  const result = await api.readCurrentFile(currentDoc, new AbortController().signal)
  assert.equal(await result.blob.text(), 'sheet')
  assert.equal(metadataReads, 2)
})

test('Zrimo viewer keeps continuous layout and accepts a detected format', () => {
  const source = readFileSync(new URL('./ZrimoReader.vue', import.meta.url), 'utf8')
  assert.match(source, /layout:\s*'continuous'/)
  assert.match(source, /format:\s*props\.format as DocumentFormat/)
  assert.match(source, /sheetOptions/)
})

test('Zrimo viewer offers a two-page spread rendered from the loaded viewer', () => {
  const source = readFileSync(new URL('./ZrimoReader.vue', import.meta.url), 'utf8')
  assert.match(source, /spreadViewport/)
  assert.match(source, /spreadHasSecond/)
  assert.match(source, /renderPage\(spreadStart/)
  assert.match(source, /navKeys.value.spreadPosition/)
})

test('reader history formats dates without times and omits the current observation label', t => {
  const source = readFileSync(new URL('./ReaderHistory.vue', import.meta.url), 'utf8')
  assert.match(source, /toLocaleDateString\(locale\.value, \{ year: 'numeric', month: 'numeric', day: 'numeric' \}\)/)
  assert.doesNotMatch(source, /toLocaleString\(/)
  assert.doesNotMatch(source, /currentObserved/)

  const result = runComponent<{ formatDate: (value: string) => string }>('ReaderHistory', 'formatDate', { doc: currentDoc, mode: 'history' }, {
    '@/api/lifecycle': { documentDetail: async () => ({}) },
    '@/api/families': {},
    '@/api/lineage': { loadLineageGraph: async (_kb: string, mode: string, root: string) => ({ mode, root_id: root, nodes: [], edges: [] }) },
    '../business/model': {}, '../lineage/model': {},
    './readerApi': { readerMetadata: async () => metadata, readerTitles: async () => new Map() },
  })
  t.after(() => result.scope.stop())
  const date = new Date('2024-01-01T00:00:00Z')
  assert.equal(result.state.formatDate(date.toISOString()), date.toLocaleDateString('en-US', { year: 'numeric', month: 'numeric', day: 'numeric' }))
})

test('reader tabs never show a vertical scrollbar of their own', () => {
  const source = readFileSync(new URL('./DocumentReaderView.vue', import.meta.url), 'utf8')
  assert.match(source, /\.reader-tabs\s*\{[^}]*overflow-x:\s*auto;[^}]*overflow-y:\s*hidden;/s)
})

test('reader picker keeps actions beside the document field instead of in an empty row', () => {
  const source = readFileSync(new URL('./DocumentReaderView.vue', import.meta.url), 'utf8')
  assert.match(source, /<div class="reader-search"[\s\S]*?<div class="reader-search__actions">/)
  assert.match(source, /grid-template-areas:\s*'kb keyword document actions'/)
  assert.match(source, /'document document actions'/)
  assert.match(source, /\.reader-tab-title\s*\{[^}]*max-width:\s*32em/)
})

test('the reader names the open action and keeps the side panel owned by pane A', () => {
  const source = readFileSync(new URL('./DocumentReaderView.vue', import.meta.url), 'utf8')
  assert.match(source, /<t-button theme="primary" :disabled="!selection" @click="openSelection\(false\)">\{\{ \$t\('reader\.open'\) \}\}<\/t-button>/)
  assert.doesNotMatch(source, /shape="square" :disabled="!selection"/)
  assert.match(source, /class="reader-panel-owner"/)
  assert.match(source, /reader\.panelOwner/)
  assert.match(source, /reader\.closePanel/)
  assert.match(source, /<ReaderHistory v-if="panel === 'history' \|\| panel === 'sources'" :doc="left"/)
  assert.match(source, /<t-radio-button value="A" :title="leftTitle">A<span class="reader-sr-only">/)
  assert.match(source, /<t-radio-button value="B" :title="rightTitle">B<span class="reader-sr-only">/)
  assert.match(source, /<ReaderPane v-for="pane in readerPanes" :key="pane.key" v-show="!right \|\| !narrow \|\| activeSide === pane.side"/)
  assert.match(source, /readerNarrow\(pageWidth\.value, !!panel\.value, narrow\.value, sidebarSpan\)/)
  assert.doesNotMatch(source, /contentRect\.width < 940/)
})

test('replacement history labels the comparison as current files and opens document IDs', () => {
  const source = readFileSync(new URL('./ReaderHistory.vue', import.meta.url), 'utf8')
  const button = source.match(/<t-button[^>]*@click="emit\('compare'[\s\S]*?<\/t-button>/)?.[0]
  assert.ok(button, 'replacement compare button is rendered')
  assert.match(button, /reader\.compareCurrentFiles/)
  assert.match(button, /id: step\.old_document_id/)
  assert.match(button, /id: step\.new_document_id/)
  assert.doesNotMatch(button, /old_version_node_id|new_version_node_id/)
})

const governanceDetail = (state: string) => ({ snapshot: { current: { state, last_event_id: `evt-${state}` }, effective_state: state } })

type PendingDetail = { kb: string; id: string; resolve: (detail: unknown) => void; reject: (error: Error) => void }

function readerPane(t: TestContext, calls: PendingDetail[]) {
  const props = vue.reactive({ doc: { kb: 'library', id: 'parent' }, fullscreenOwner: true })
  const run = runComponent<{
    result: vue.Ref<unknown>
    governance: vue.Ref<{ state?: string; inherited: boolean } | undefined>
    governancePending: vue.Ref<boolean>
  }>('ReaderPane', 'result,governance,governancePending', props, {
    '@/api/lifecycle': {
      documentDetail: (kb: string, id: string) => new Promise((resolve: (detail: unknown) => void, reject: (error: Error) => void) => { calls.push({ kb, id, resolve, reject }) }),
    },
    '@/utils/governanceDisplay': governanceDisplay,
    '@/utils/tagDisplay': tagDisplay,
    './useReaderQuickAnswer': { useReaderQuickAnswer: () => ({ openQuestion: () => {} }) },
    './readerApi': {
      readCurrentFile: () => new Promise(() => {}), readCorrectionFile: () => new Promise(() => {}),
      readerError: () => 'unsupported', zrimoFormat: () => 'docx', isZrimoReadable: () => false,
    },
    './ZrimoReader.vue': {},
  })
  t.after(() => run.scope.stop())
  return { run, props }
}

test('the reader pane shows the governance of the displayed document and ignores a superseded read', async t => {
  const calls: PendingDetail[] = []
  const { run, props } = readerPane(t, calls)
  const file = (id: string) => ({ blob: new Blob(['x']), metadata: { id, knowledge_base_id: 'library', tags: [{ id: 'tag', name: '合同' }] } })

  run.state.result.value = file('parent')
  assert.equal(calls.length, 1)
  assert.deepEqual({ kb: calls[0].kb, id: calls[0].id }, { kb: 'library', id: 'parent' })
  assert.equal(run.state.governancePending.value, true)
  calls[0].resolve(governanceDetail('active'))
  await nextTask()
  assert.equal(run.state.governance.value?.state, 'active')
  assert.equal(run.state.governancePending.value, false)

  props.doc = { kb: 'library', id: 'child' }
  run.state.result.value = file('child')
  assert.equal(calls.length, 2)
  assert.deepEqual({ kb: calls[1].kb, id: calls[1].id }, { kb: 'library', id: 'child' })
  const governanceAfterSwitch = run.state.governance.value
  assert.equal(governanceAfterSwitch, undefined, 'switching documents must clear the previous state')
  assert.equal(run.state.governancePending.value, true)
  calls[1].resolve(governanceDetail('pending'))
  await nextTask()
  calls[0].resolve(governanceDetail('archived'))
  await nextTask()
  assert.equal(run.state.governance.value?.state, 'pending', 'a superseded read must not overwrite the current document')
})

test('a failed lifecycle read leaves the pane unverified instead of keeping the previous state', async t => {
  const calls: PendingDetail[] = []
  const { run, props } = readerPane(t, calls)
  const file = (id: string) => ({ blob: new Blob(['x']), metadata: { id, knowledge_base_id: 'library', tags: [{ id: 'tag', name: '合同' }] } })

  run.state.result.value = file('parent')
  calls[0].resolve(governanceDetail('active'))
  await nextTask()
  assert.equal(run.state.governance.value?.state, 'active')

  props.doc = { kb: 'library', id: 'child' }
  run.state.result.value = file('child')
  calls[1].reject(new Error('lifecycle read model unavailable'))
  await nextTask()
  assert.equal(run.state.governancePending.value, false, 'a failed read must stop the loading state')
  assert.equal(run.state.governance.value, undefined, 'a failed read must not keep the previous document state')
})

test('reader comparison explains only an identical current selection; closing restores focus only inside this reader', async t => {
  const route = vue.reactive({ query: { kb: 'library', doc: 'a', version: undefined as string | undefined } })
  const replace: unknown[] = []
  const changes: string[] = []
  const selection = vue.ref('a')
  const result = runComponent<{
    pickerKB: vue.Ref<string>; duplicateSelection: vue.Ref<boolean>; openSelection(compare: boolean): void
    root: vue.Ref<unknown>; panel: vue.Ref<string>; closePanel(): void
  }>('DocumentReaderView', 'pickerKB, duplicateSelection, openSelection, root, panel, closePanel', {}, {
    vue: { ...vue, onMounted() {}, onBeforeUnmount() {} },
    'vue-router': { useRoute: () => route, useRouter: () => ({ options: { history: { state: {} } }, replace: (item: unknown) => replace.push(item) }) },
    'tdesign-vue-next': {}, '@/api/knowledge-base': {}, '@/api/business': {}, '@/utils/desktopDownload': {},
    '@/stores/auth': { useAuthStore: () => ({ isLoggedIn: false }) },
    '@/stores/documentReader': { useDocumentReaderStore: () => ({ scope: 'tenant', visit() {} }) },
    '@/utils/request': {}, '../business/model': { relationSentence }, './readerApi': {}, './readerRelations': readerRelations,
    './useReaderQuickAnswer': { useReaderQuickAnswer: () => ({}) },
    './readerPicker': { useReaderPickerFiles: () => ({ selection, fileOptions: vue.ref([{ value: 'a' }]) }) },
  })
  t.after(() => result.scope.stop())
  const state = result.state
  state.pickerKB.value = 'library'
  assert.equal(state.duplicateSelection.value, true)
  state.openSelection(true)
  assert.equal(replace.length, 0)
  route.query.version = 'fixed-old'
  assert.equal(state.duplicateSelection.value, false)
  state.openSelection(true)
  assert.equal(replace.length, 1)
  route.query.version = undefined
  state.pickerKB.value = 'other'
  assert.equal(state.duplicateSelection.value, false)
  state.root.value = { querySelector: (selector: string) => ({ focus: () => changes.push(selector) }) }
  state.panel.value = 'attachments'
  state.closePanel()
  assert.equal(state.panel.value, '')
  assert.deepEqual(changes, ['[data-reader-panel-trigger="attachments"]'])
  state.panel.value = 'history'
  state.panel.value = 'relations' // route/switch handlers do not return focus
  state.root.value = null
  state.closePanel()
  assert.equal(changes.length, 1)
  const template = parse(readFileSync(new URL('./DocumentReaderView.vue', import.meta.url), 'utf8')).descriptor.template!.content
  assert.match(template, /:disabled="!selection \|\| duplicateSelection"/)
  assert.match(template, /id="reader-compare-hint"[^>]*role="status"/)
  assert.match(template, /:data-reader-panel-trigger="item.id"/)
  assert.match(template, /@click="closePanel"/)
})

function comparison(t: TestContext, left: model.ReaderDocument, right?: model.ReaderDocument) {
  const route = vue.reactive({ query: model.readerRoute(left, right).query, fullPath: '/platform/document-reader' })
  const state = { readerOrigin: 'workbench-snapshot', readerSource: true, back: '/platform/chat/session' }
  const session = vue.reactive({
    scope: 'tenant-A',
    tabs: [...[left, right].filter((doc): doc is model.ReaderDocument => !!doc), { kb: 'library', id: 'other-tab' }].map(doc => ({ doc })),
    visit() {},
    close(doc: model.ReaderDocument) { this.tabs = this.tabs.filter(tab => model.readerKey(tab.doc) !== model.readerKey(doc)) },
  })
  const navigations: { name: string; query?: typeof route.query; state: object }[] = []
  const result = runComponent<{
    activeSide: vue.Ref<'A' | 'B'>
    closeTab: (doc: model.ReaderDocument) => void
    exitCompare: () => void
    readerPanes: vue.ComputedRef<{ key: string; doc: model.ReaderDocument }[]>
    visibleTabs: vue.ComputedRef<typeof session.tabs>
    canReturnToSource: vue.ComputedRef<boolean>
  }>('DocumentReaderView', 'activeSide, closeTab, exitCompare, readerPanes, visibleTabs, canReturnToSource', {}, {
    vue: { ...vue, onMounted() {}, onBeforeUnmount() {} },
    'vue-router': { useRoute: () => route, useRouter: () => ({
      options: { history: { state } },
      replace: (location: typeof navigations[number]) => {
        navigations.push(location)
        route.query = location.query ?? {}
        route.fullPath += '/'
      },
    }) },
    'tdesign-vue-next': {}, '@/api/knowledge-base': {}, '@/utils/desktopDownload': {}, '@/api/business': {},
    '@/stores/auth': { useAuthStore: () => ({ isLoggedIn: false }) },
    '@/stores/documentReader': { useDocumentReaderStore: () => session },
    '@/utils/request': {}, '../business/model': { relationSentence },
    './useReaderQuickAnswer': { useReaderQuickAnswer: () => ({}) },
    './readerPicker': { useReaderPickerFiles: () => ({}) }, './readerRelations': readerRelations,
    './readerApi': {},
  })
  t.after(() => result.scope.stop())
  function assertKept(doc: model.ReaderDocument) {
    const navigation = navigations.at(-1)
    assert.ok(navigation, 'leaving compare replaces the reader route')
    assert.equal(navigation.name, 'document-reader')
    const intent = model.readerIntent(navigation.query as Parameters<typeof model.readerIntent>[0])
    assert.ok(intent?.left)
    assert.equal(model.readerKey(intent.left), model.readerKey(doc))
    assert.equal(intent.right, undefined)
    assert.deepEqual(navigation.state, { readerOrigin: state.readerOrigin, readerSource: true })
    assert.equal(result.state.canReturnToSource.value, true)
  }
  return { session, navigations, ...result.state, assertKept }
}

const compareA = { kb: 'library', id: 'policy-a' }
const compareB = { kb: 'comparison-library', id: 'policy-b' }
const pinnedA = { ...compareA, version: 'policy-v1' }
const correctionB = { ...pinnedA, kind: 'correction' } as const

test('exit compare keeps the active ordinary document and reuses its live pane', t => {
  const reader = comparison(t, compareA, compareB)
  const previousPane = reader.readerPanes.value[1]
  reader.activeSide.value = 'B'
  reader.exitCompare()
  reader.assertKept(compareB)
  const [remainingPane] = reader.readerPanes.value
  assert.equal(remainingPane.key, previousPane.key)
  assert.equal(remainingPane.doc, previousPane.doc, 'keep the same document prop to avoid resetting the viewer')
  assert.equal(reader.activeSide.value, 'A')
  assert.equal(reader.session.tabs.length, 3, 'exiting compare does not close either session tab')
})

test('closing tab B leaves A, and closing A preserves the exact pinned B', t => {
  const first = comparison(t, compareA, compareB)
  const previousPane = first.readerPanes.value[0]
  first.activeSide.value = 'B'
  first.closeTab(compareB)
  first.assertKept(compareA)
  assert.equal(first.readerPanes.value[0].key, previousPane.key)
  assert.equal(first.readerPanes.value[0].doc, previousPane.doc)
  assert.equal(first.activeSide.value, 'A')
  assert.ok(!first.session.tabs.some(tab => tab.doc.id === compareB.id))

  const pinnedB = { ...compareB, version: 'b-v1' }
  const second = comparison(t, compareA, pinnedB)
  second.closeTab(compareA)
  second.assertKept(pinnedB)
  assert.ok(!second.session.tabs.some(tab => tab.doc.id === compareA.id))
})

test('closing an unrelated tab leaves both comparison panes in place', t => {
  const reader = comparison(t, compareA, compareB)
  reader.closeTab({ kb: 'library', id: 'other-tab' })
  assert.equal(reader.navigations.length, 0)
  assert.equal(reader.session.tabs.length, 2)
})

test('a correction is B-only: exiting or closing its original retains the pinned A', t => {
  const onExit = comparison(t, pinnedA, correctionB)
  onExit.activeSide.value = 'B'
  onExit.exitCompare()
  onExit.assertKept(pinnedA)
  assert.equal(onExit.activeSide.value, 'A')
  assert.ok(!onExit.visibleTabs.value.some(tab => tab.doc.kind === 'correction'))

  const onClose = comparison(t, pinnedA, correctionB)
  onClose.closeTab(pinnedA)
  onClose.assertKept(pinnedA)
  assert.ok(!onClose.visibleTabs.value.some(tab => tab.doc.kind === 'correction'))
})

test('single-pane tab closing still falls back to another ordinary tab, never to a stale correction', t => {
  const reader = comparison(t, compareA)
  reader.session.tabs.push({ doc: correctionB })
  reader.closeTab(compareA)
  reader.assertKept({ kb: 'library', id: 'other-tab' })
})

test('legacy links with identical pinned versions give the two mounted panes distinct keys', t => {
  const reader = comparison(t, pinnedA, pinnedA)
  assert.equal(new Set(reader.readerPanes.value.map(pane => pane.key)).size, 2)
  reader.exitCompare()
  reader.assertKept(pinnedA)
})

test('B is closable without waiting for the viewer to register a tab', t => {
  const reader = comparison(t, compareA, pinnedA)
  reader.session.close(pinnedA)
  const tab = reader.visibleTabs.value.find(tab => model.readerKey(tab.doc) === model.readerKey(pinnedA))
  assert.ok(tab)
  reader.closeTab(tab.doc)
  reader.assertKept(compareA)
})
