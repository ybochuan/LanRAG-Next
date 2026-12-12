import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { translate } from '../../test-utils/i18n'
import * as model from './model'
import * as readerModel from '../document-reader/model'
import { requestFence } from '../lifecycle/model'

const readerApiCode = ts.transpileModule(readFileSync(new URL('../document-reader/readerApi.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText

// Execute the actual setup script with controlled API completion and router hooks.
function mountSetup(
  api: Record<string, unknown>,
  lifecycle: Record<string, unknown> = {},
  props: { section: 'associations' | 'feedback-governance' | 'revisions'; scope?: string; canWrite?: boolean; inboxOnly?: boolean; document?: { id: string; title: string } } = { section: 'revisions' },
  auth = vue.reactive({ effectiveTenantId: 7, isLoggedIn: true, admin: false }),
  routeQuery: Record<string, unknown> = {},
  native: Record<string, unknown> = {},
  lite = false,
) {
  const guards: (() => boolean | void)[] = []
  const events: unknown[][] = []
  const warnings: string[] = []
  const scope = vue.effectScope()
  let overviewCalls = 0
  let nextID = 0
  class Element {
    dataset: Record<string, string> = {}
    focuses = 0
    focus() { this.focuses++ }
  }
  const source = parse(readFileSync(new URL('./BusinessView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
  const modules: Record<string, unknown> = {
    vue: { ...vue, useId: () => 'test-' + nextID++, onMounted() {}, onBeforeUnmount() {} },
    'tdesign-vue-next': { MessagePlugin: { warning: (message: string) => warnings.push(message) } },
    'vue-router': { useRoute: () => ({ query: routeQuery }), useRouter: () => ({ options: { history: { state: {} } } }), onBeforeRouteLeave: (guard: () => boolean) => guards.push(guard), onBeforeRouteUpdate: (guard: () => boolean) => guards.push(guard) },
    '@/api/modelSupervisor': { isPackagedDesktop: () => lite },
    '@/stores/auth': { useAuthStore: () => ({ get effectiveTenantId() { return auth.effectiveTenantId }, get isLoggedIn() { return auth.isLoggedIn }, hasRole: () => auth.admin }) },
    'vue-i18n': { useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => translate(key, params), locale: { value: 'zh-CN' } }) },
    '@/api/knowledge-base': { listKnowledgeBases: async () => ({ success: true, data: [] }), ...native },
    '@/api/lifecycle': {
      authority: async () => { overviewCalls++; return { can_write: true } },
      ...lifecycle,
    },
    '@/api/business': { documentTitle: async () => '', documentTitles: async () => ({}), relationRecords: api.list, ...api },
    './CreateForm.vue': {}, './DocumentPicker.vue': {}, '../lifecycle/model': { requestFence }, './model': model,
    '../document-reader/model': readerModel,
    '../business/model': model,
  }
  const readerApi = {}
  new Function('require', 'exports', readerApiCode)((id: string) => modules[id], readerApi)
  modules['../document-reader/readerApi'] = readerApi
  const state = scope.run(() => new Function('require', 'defineProps', 'defineEmits', 'defineExpose', 'setInterval', 'clearInterval', 'window', 'exports', `${code}\nreturn {isLiteProduct,openAssociationGraph,familyEndpoints,openEndpointFamily,kb,detail,clauseDecision,clauseDecisionNote,pending,canWrite,perform,beginWrite,confirmWrite,resetScope,loadTitles,loadRecords,loadAuthority,loadKBs,titles,records,error,authorityError,feedbackTab,queryDocument,queryResult,queryRelated,correctionSource,correctionSourceLoading,correctionSourceError,loadCorrectionSource, recordReaderEntries, readRecord, openRecord, readerState, restoreReaderState, queryError, queryWarning, visibleQueryRows};`)(
    (id: string) => modules[id], () => props, () => (...args: unknown[]) => events.push(args), () => {}, () => 0, () => {}, { addEventListener() {}, removeEventListener() {} }, {},
  ))
  return { state, events, warnings, guards, props, overviewCalls: () => overviewCalls, stop: () => scope.stop() }
}

test('the graph shortcut in associations is restricted to non-Lite products', async () => {
  const template = parse(readFileSync(new URL('./BusinessView.vue', import.meta.url), 'utf8')).descriptor.template!.content
  assert.match(template, /<t-button v-if="!isLiteProduct"[^>]*@click="openAssociationGraph"/)
  const app = mountSetup({}, {}, { section: 'associations', scope: 'kb' }, undefined, {}, {}, true)
  try {
    assert.equal(app.state.isLiteProduct, true)
    app.state.kb.value = 'kb'
    await app.state.openAssociationGraph()
  } finally { app.stop() }
})

const supplement = { id: 'supplement:edge-a', revision: 3, status: 'supplement_declared', edge_type: 'supplements',
  knowledge_base_id: 'kb-a', document_id: 'notice-a', source_version_id: 'notice-v1',
  target_knowledge_base_id: 'kb-a', target_document_id: 'policy-b', target_version_id: 'policy-v1' }
const readEndpoint = async (id: string) => ({ success: true, data: { id, knowledge_base_id: 'kb-a', file_hash: id === 'policy-b' ? 'policy-v2' : 'notice-v1' } })
function mountRelation(document: string, rows = async (_id: string) => [supplement], read = readEndpoint) {
  return mountSetup({ relationRecords: async (_kb: string, _page: number, _filters: unknown, endpoint: string, id: string) => {
    assert.equal(endpoint, document)
    return id ? rows(id) : []
  }, related: async () => [] }, {}, { section: 'associations', scope: 'kb-a', document: { id: document, title: document } },
  undefined, {}, { getKnowledgeDetails: read })
}

test('relation review labels resolve target_inactive instead of exposing the raw key', () => {
  const label = model.relationReviewLabel('target_inactive', translate)
  assert.equal(label, '关联目标已不是当前有效版本')
  assert.ok(!label.includes('relationReview.'))
})

test('association deep link opens the original fixed record within the selected endpoint', async () => {
  const requests: unknown[][] = []
  const view = mountSetup({
    relationRecords: async (_kb: string, page: number, filters: { documentId: string }, _document: string, id: string) => {
      requests.push([page, filters.documentId, id])
      return id ? [supplement] : []
    },
    related: async () => [],
  }, {}, { section: 'associations', scope: 'kb-a' }, undefined,
  { kb: 'kb-a', view: 'associations', relationEndpoint: 'notice-a', record: supplement.id },
  { getKnowledgeDetails: readEndpoint })
  try {
    await view.state.loadKBs()
    await new Promise(resolve => setTimeout(resolve, 0))
    assert.deepEqual(requests, [[1, 'notice-a', ''], [1, 'notice-a', supplement.id]])
    assert.equal(view.state.detail.value?.target_version_id, 'policy-v1')
  } finally { view.stop() }
})

test('new and legacy reader clause shortcuts scope the list without querying unrelated current edges', async () => {
  const query = vue.reactive<Record<string, string>>({ kb: 'kb-a', view: 'associations', relationDocument: 'old', relationType: 'exception_to' })
  const lists: string[][] = [], panels: string[][] = []
  const view = mountSetup({
    relationRecords: async (kb: string, page: number, filters: {documentId:string;edgeType:string}) => {
      lists.push([kb, filters.documentId, filters.edgeType, String(page)])
      return []
    },
    related: async (kb: string, id: string) => { panels.push([kb, id]); return [{edge_type:'cites'}] },
  }, {}, { section: 'associations', scope: 'kb-a' }, undefined, query)
  const settle = () => new Promise(resolve => setImmediate(resolve))
  try {
    await view.state.loadKBs(); await settle()
    assert.deepEqual(lists, [['kb-a', 'old', 'exception_to', '1']])
    assert.equal(view.state.queryResult.value, undefined)
    delete query.relationDocument
    Object.assign(query, { relationEndpoint: 'new', relationType: 'conflicts_with' })
    await settle()
    assert.deepEqual(lists.at(-1), ['kb-a', 'new', 'conflicts_with', '1'])
    assert.equal(view.state.queryResult.value, undefined)
    query.relationType = 'exception_to'
    await settle()
    assert.deepEqual(lists.at(-1), ['kb-a', 'new', 'exception_to', '1'])
    assert.equal(view.state.queryResult.value, undefined)
    delete query.relationEndpoint; delete query.relationType
    await settle()
    assert.deepEqual(lists.at(-1), ['kb-a', '', '', '1'])
    assert.equal(view.state.queryResult.value, undefined)
    assert.deepEqual(panels, [])
    assert.equal(lists.length, 4)
  } finally { view.stop() }
})

test('a same-KB clause navigation fences the previous list, current relations and detail', async () => {
  const query = vue.reactive<Record<string,string>>({ kb:'kb-a', view:'associations', relationDocument:'a', relationEndpoint:'a' })
  const releases: Array<() => void> = []
  const hold = (row: unknown) => new Promise(resolve => { releases.push(() => resolve([row])) })
  const view = mountSetup({
    relationRecords: async (_kb:string, _page:number, filters:{documentId:string}, _doc:string, id:string) =>
      filters.documentId === 'a' ? hold({id:id || 'old-list'}) : [{id:'new-list'}],
    related: async (_kb:string, id:string) => id === 'a' ? hold({document_id:'old-peer',edge_type:'exception_to'}) : [{document_id:'new-peer',edge_type:'exception_to'}],
  }, {}, { section:'associations', scope:'kb-a' }, undefined, query)
  try {
    await view.state.loadKBs(); await vue.nextTick()
    const pendingDetail = view.state.openRecord({ id:'old-detail' })
    assert.equal(releases.length, 3)
    delete query.relationDocument
    Object.assign(query, { relationEndpoint:'b', relationType:'exception_to' })
    await new Promise(resolve => setImmediate(resolve))
    releases.forEach(release => release())
    await pendingDetail; await new Promise(resolve => setImmediate(resolve))
    assert.deepEqual(view.state.records.value, [{id:'new-list'}])
    assert.equal(view.state.queryResult.value, undefined)
    assert.equal(view.state.detail.value, undefined)
    assert.equal(view.state.error.value, '')
  } finally { view.stop() }
})

test('panel-only and cross-KB queries keep their independent list endpoint', async () => {
  const query = vue.reactive<Record<string,string>>({ kb:'kb-a', view:'associations', relationDocument:'peer' })
  const view = mountSetup({
    relationRecords: async () => [],
    related: async () => [{edge_type:'cites'}],
  }, {}, { section:'associations', scope:'kb-a' }, undefined, query)
  try {
    await view.state.loadKBs(); await new Promise(resolve => setImmediate(resolve))
    assert.equal(view.state.readerState().relationFilters.documentId, '')
    Object.assign(query, { relationKB:'kb-b', relationType:'conflicts_with' })
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(view.state.readerState().queryScope, 'kb-b')
    assert.equal(view.state.readerState().relationFilters.documentId, '')
    assert.deepEqual(view.state.visibleQueryRows.value, [{edge_type:'cites'}])
    delete query.relationKB
    Object.assign(query, { relationEndpoint:'explicit', relationPage:'3' })
    await new Promise(resolve => setImmediate(resolve))
    assert.equal(view.state.readerState().relationFilters.documentId, 'explicit')
    assert.equal(view.state.readerState().queryDocument, 'peer')
    assert.equal(view.state.readerState().page, 3)
  } finally { view.stop() }
})

test('a remounted KB ignores the old KB route and can restore an unscoped clause bookmark in its own scope', async () => {
  const query = vue.reactive<Record<string,string>>({ kb:'kb-a', view:'associations', relationEndpoint:'old-a', relationType:'exception_to' })
  const lists: string[][] = []
  const view = mountSetup({
    relationRecords: async (kb:string, _page:number, filters:{documentId:string;edgeType:string}) => {
      lists.push([kb, filters.documentId, filters.edgeType])
      return []
    },
  }, {}, {section:'associations', scope:'kb-b'}, undefined, query)
  try {
    await view.state.loadKBs(); await new Promise(resolve => setImmediate(resolve))
    assert.deepEqual(lists, [], 'KB B must not use a link that still belongs to A')
    query.kb = 'kb-b'
    delete query.relationEndpoint; delete query.relationType
    await new Promise(resolve => setImmediate(resolve))
    assert.deepEqual(lists, [['kb-b', '', '']])
    delete query.kb
    Object.assign(query, {relationDocument:'bookmark-b', relationType:'conflicts_with'})
    await new Promise(resolve => setImmediate(resolve))
    assert.deepEqual(lists.at(-1), ['kb-b', 'bookmark-b', 'conflicts_with'])
    assert.equal(view.state.queryResult.value, undefined)
  } finally { view.stop() }
})

test('a historical document relation query warns instead of reporting a record conflict', async () => {
  const view = mountSetup({ list: async () => [], related: async () => { throw { $httpStatus: 409 } } },
    {}, { section: 'associations', scope: 'kb-a', document: { id: 'old-b', title: 'old-b' } })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.queryDocument.value = 'old-b'
    await view.state.queryRelated()
    assert.equal(view.state.queryWarning.value, true)
    assert.equal(view.state.queryError.value, translate('workbench.businessView.relationQueryUnavailable'))
    assert.notEqual(view.state.queryError.value, translate('workbench.businessErrors.conflict'))
  } finally { view.stop() }
})

test('a manual relation query and record writes keep the 409 conflict message', async () => {
  assert.equal(model.businessError({ $httpStatus: 409 }, translate), translate('workbench.businessErrors.conflict'))
  const view = mountSetup({ list: async () => [], related: async () => { throw { $httpStatus: 409 } } }, {}, { section: 'associations' })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.queryDocument.value = 'doc-a'
    await view.state.queryRelated()
    assert.equal(view.state.queryWarning.value, false)
    assert.equal(view.state.queryError.value, translate('workbench.businessErrors.conflict'))
  } finally { view.stop() }
})

for (const endpoint of ['notice-a', 'policy-b']) test(`supplement evidence retains A → B version order when opened from ${endpoint}`, async () => {
  const view = mountRelation(endpoint)
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    await view.state.openRecord(supplement)
    await view.state.readRecord(view.state.recordReaderEntries.value[0])
    assert.deepEqual(view.events.at(-1), ['read', {
      left: { kb: 'kb-a', id: 'notice-a', version: 'notice-v1' }, right: { kb: 'kb-a', id: 'policy-b', version: 'policy-v1' },
      source: { kind: 'business', section: 'associations', record: supplement.id, evidence: supplement.id },
    }])
    view.state.pending.value = { intent: { action: 'relation_confirm' } }
    await view.state.readRecord(view.state.recordReaderEntries.value[0])
    assert.equal(view.events.filter(event => event[0] === 'read').length, 1)
  } finally { view.stop() }
})

for (const record of [{ ...supplement, target_version_id: '' }, { ...supplement, status: 'revoked' }]) {
  test(`an association with ${record.target_version_id ? 'revoked status' : 'a missing pin'} offers no evidence reader`, async () => {
    const view = mountRelation('notice-a', async () => [record])
    try {
      view.state.kb.value = 'kb-a'; await vue.nextTick()
      await view.state.openRecord(supplement)
      assert.deepEqual(view.state.recordReaderEntries.value, [])
    } finally { view.stop() }
  })
}

for (const failure of ['revoked', 'record changes endpoint', 'peer denied', 'peer identity mismatch']) {
  test(`association evidence rechecks and clears detail when ${failure}`, async () => {
    let record = supplement
    let read = readEndpoint
    const view = mountRelation('policy-b', async () => [record], id => read(id))
    try {
      view.state.kb.value = 'kb-a'; await vue.nextTick()
      await view.state.openRecord(supplement)
      const entry = view.state.recordReaderEntries.value[0]
      assert.ok(entry)
      if (failure === 'revoked') record = { ...supplement, status: 'revoked', revision: 4 }
      if (failure === 'record changes endpoint') record = { ...supplement, document_id: 'other-notice' }
      if (failure === 'peer denied') read = async id => {
        if (id === 'notice-a') throw { $httpStatus: 403 }
        return readEndpoint(id)
      }
      if (failure === 'peer identity mismatch') read = async id => id === 'notice-a' ? readEndpoint('foreign') : readEndpoint(id)
      await view.state.readRecord(entry)
      assert.equal(view.state.detail.value, undefined)
      assert.deepEqual(view.state.recordReaderEntries.value, [])
      assert.ok(!view.events.some(event => event[0] === 'read'))
      if (failure.startsWith('peer')) {
        await view.state.openRecord(supplement)
        assert.equal(view.state.detail.value, undefined)
      }
    } finally { view.stop() }
  })
}

test('a pending evidence check cannot reopen a relation after switching records', async () => {
  let release!: (rows: typeof supplement[]) => void
  let delay = false
  const newer = { ...supplement, id: 'supplement:edge-b', target_version_id: 'policy-v2' }
  const view = mountRelation('policy-b', async id => id === newer.id ? [newer] : delay ? new Promise(resolve => { release = resolve }) : [supplement])
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    await view.state.openRecord(supplement)
    delay = true
    const pending = view.state.readRecord(view.state.recordReaderEntries.value[0])
    assert.equal(typeof release, 'function')
    await view.state.openRecord(newer)
    release([supplement]); await pending
    assert.equal(view.state.detail.value?.id, newer.id)
    assert.ok(!view.events.some(event => event[0] === 'read'))
  } finally { view.stop() }
})

test('record query opens the referenced feedback record after the list loads', async () => {
  const row = { id: 'fb-route', revision: 1, status: 'pending_review', topic: '路由反馈' }
  const calls: Array<[string, number, string]> = []
  const view = mountSetup({
    list: async (_kb: string, kind: string, page: number, id = '') => {
      calls.push([kind, page, id])
      return kind === 'feedback' ? [row] : []
    },
  }, {}, { section: 'feedback-governance', scope: 'kb-a' }, undefined, { kb: 'kb-a', view: 'feedback-materials', feedbackTab: 'review', record: 'fb-route' })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.detail.value?.id, 'fb-route')
    assert.ok(calls.some(([kind, page, id]) => kind === 'feedback' && page === 1 && id === 'fb-route'), 'the referenced record must be read by its existing ID')
  } finally { view.stop() }
})

test('feedback with restricted evidence never offers a reader entry', async () => {
  const view = mountSetup({ list: async () => [] }, {}, { section: 'feedback-governance', scope: 'kb-a' })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.detail.value = { id: 'feedback-a', revision: 3, feedback_context: { snapshot_restricted: true }, citation_document_ids: ['protected'] }
    assert.deepEqual(view.state.recordReaderEntries.value, [])
  } finally { view.stop() }
})

const correctionQuery = { kb: 'kb-a', guidance: 'correction-a', correctionDocument: 'doc-a', correctionVersion: 'v1', correctionRevision: '2' }

for (const type of ['manual', 'file'] as const) {
  test('a correction selects the existing ' + type + ' revision flow for the exact source', async () => {
    const calls: unknown[][] = []
    const view = mountSetup({ list: async () => [], verifyCorrectionRevision: async (...args: unknown[]) => {
      calls.push(args)
      return '制度 A'
    } }, {}, { section: 'revisions', scope: 'kb-a', canWrite: true }, undefined, correctionQuery, {
      getKnowledgeDetails: async (id: string) => ({ success: true, data: { id, type, knowledge_base_id: 'kb-a', metadata: { status: 'publish' } } }),
    })
    try {
      view.state.kb.value = 'kb-a'; await vue.nextTick()
      view.state.canWrite.value = true
      await view.state.loadCorrectionSource()
      const selection = { id: 'correction-a', document_id: 'doc-a', version_id: 'v1', revision: 2 }
      assert.deepEqual(calls.at(-1), ['kb-a', selection])
      assert.deepEqual(view.state.correctionSource.value, { ...selection, title: '制度 A', type })
    } finally { view.stop() }
  })
}

test('a correction route fails closed on a foreign source, draft manual, or lost write authority', async () => {
  let sourceRead: () => Promise<unknown> = async () => ({ success: true, data: { id: 'doc-a', type: 'file', knowledge_base_id: 'kb-b' } })
  const view = mountSetup({ list: async () => [], verifyCorrectionRevision: async () => '制度 A' }, {},
    { section: 'revisions', scope: 'kb-a', canWrite: true }, undefined, correctionQuery, {
      getKnowledgeDetails: () => sourceRead(),
    })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.canWrite.value = true
    await view.state.loadCorrectionSource()
    assert.equal(view.state.correctionSource.value, undefined)
    assert.match(view.state.correctionSourceError.value, /无法核对/)
    sourceRead = async () => ({ success: true, data: { id: 'doc-a', type: 'manual', knowledge_base_id: 'kb-a', metadata: { status: 'draft' } } })
    await view.state.loadCorrectionSource()
    assert.equal(view.state.correctionSource.value, undefined)
    assert.match(view.state.correctionSourceError.value, /不支持正式修订/)
    let release!: (value: unknown) => void
    sourceRead = () => new Promise(resolve => { release = resolve })
    const check = view.state.loadCorrectionSource()
    await Promise.resolve()
    view.state.canWrite.value = false
    release({ success: true, data: { id: 'doc-a', type: 'file', knowledge_base_id: 'kb-a' } })
    await check
    assert.equal(view.state.correctionSource.value, undefined)
    assert.equal(view.state.correctionSourceLoading.value, false)
  } finally { view.stop() }
})

test('unknown write keeps its original retry when navigating to another business view', async () => {
  const view = mountSetup({ list: async () => [] })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    const pending = { kb: 'kb-a', intent: model.buildIntent('feedback_create', undefined, { topic: 'topic', text: 'content' }, 'original-operation') }
    view.state.pending.value = pending
    assert.equal(view.guards.length, 2)
    for (const guard of view.guards) assert.equal(guard(), false)
    assert.equal(view.state.pending.value.intent.body.operation_id, 'original-operation')
    view.state.pending.value = undefined
    for (const guard of view.guards) assert.equal(guard(), true)
  } finally { view.stop() }
})

test('document titles are resolved once in a single batch with unique ids', async () => {
  const calls: Array<{ kb: string; ids: string[] }> = []
  const view = mountSetup({
    documentTitles: async (kb: string, ids: string[]) => {
      calls.push({ kb, ids })
      return { 'doc-a': '文档 A', 'doc-b': '文档 B' }
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    await view.state.loadTitles(['doc-a', 'doc-b', 'doc-a'])
    assert.deepEqual(calls, [{ kb: 'kb-a', ids: ['doc-a', 'doc-b'] }])
    assert.equal(view.state.titles.value.get('doc-a'), '文档 A')
    assert.equal(view.state.titles.value.get('doc-b'), '文档 B')
  } finally { view.stop() }
})

test('current relations resolve titles for the selected document and peers', async () => {
  const view = mountSetup({
    list: async () => [],
    related: async () => [{ document_id: 'peer', edge_type: 'cites', direction: 'incoming', confidence: 1 }],
    documentTitles: async () => ({ source: '制度 A', peer: '引用 B' }),
  }, {}, { section: 'associations' })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.queryDocument.value = 'source'
    await view.state.queryRelated()
    assert.equal(view.state.queryResult.value[0].document_id, 'peer')
    assert.equal(view.state.titles.value.get('source'), '制度 A')
    assert.equal(view.state.titles.value.get('peer'), '引用 B')
  } finally { view.stop() }
})

test('changing the selected document discards an earlier relation response', async () => {
  let release!: (rows: unknown[]) => void
  const view = mountSetup({
    list: async () => [],
    related: async () => new Promise(resolve => { release = resolve }),
  }, {}, { section: 'associations' })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.queryDocument.value = 'old'
    const old = view.state.queryRelated()
    view.state.queryDocument.value = 'new'
    release([{ document_id: 'old-peer', edge_type: 'cites', direction: 'incoming', confidence: 1 }])
    await old
    assert.equal(view.state.queryResult.value, undefined)
  } finally { view.stop() }
})

test('authority failure is separated from the record-list error', async () => {
  const view = mountSetup(
    { list: async () => [] },
    { authority: async () => { throw { $httpStatus: 503 } } },
  )
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    await view.state.loadAuthority()
    assert.equal(view.state.error.value, '')
    assert.match(view.state.authorityError.value, /权限信息暂不可用/)
  } finally { view.stop() }
})

test('embedded business view reuses the authority supplied by LifecycleView without loading overview', async () => {
  const view = mountSetup({ list: async () => [] }, {}, { section: 'revisions', scope: 'kb-a', canWrite: true })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    await view.state.loadAuthority()
    assert.equal(view.state.canWrite.value, true)
    assert.equal(view.overviewCalls(), 0)
  } finally { view.stop() }
})

test('completed write cannot replace new scope details after its slow list refresh', async () => {
  let release!: (rows: unknown[]) => void
  let defer = false
  const view = mountSetup({
    write: async () => ({ id: 'old-proposal', revision: 2, status: 'approved' }),
    list: async (kb: string, _kind: string, _page: number, id?: string) => {
      if (defer && kb === 'kb-a' && !id) return new Promise(resolve => { release = resolve })
      return []
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    view.state.canWrite.value = true
    view.state.pending.value = { kb: 'kb-a', intent: model.buildIntent('revision_approve', { id: 'old-proposal', revision: 1, status: 'pending_review' }, {}, 'approve') }
    defer = true
    const operation = view.state.perform(); await vue.nextTick()
    assert.equal(typeof release, 'function')
    view.state.kb.value = 'kb-b'; await vue.nextTick()
    view.state.detail.value = { id: 'new-proposal', revision: 4, status: 'pending_review' }
    release([]); await operation
    assert.equal(view.state.detail.value?.id, 'new-proposal')
  } finally { view.stop() }
})

test('publishing a split part submits its revision and reloads the batch', async () => {
  const batch = { id: 'batch', status: 'approved', revision: 2, record_kind: 'split_batch' }
  const part = { id: 'part', status: 'indexed', revision: 4, record_kind: 'split_part', split_id: batch.id }
  const refreshed = { ...batch, split_parts: [{ ...part, status: 'published', revision: 5 }] }
  const writes: unknown[] = []
  const view = mountSetup({
    list: async (_kb: string, _kind: string, _page: number, id?: string) => !id || id === batch.id ? [refreshed] : [],
    write: async (_kb: string, action: string, body: unknown) => {
      writes.push([action, body])
      return { ...part, status: 'published', revision: 5 }
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    view.state.canWrite.value = true
    view.state.detail.value = batch
    await view.state.beginWrite('revision_publish', {}, part)
    await view.state.confirmWrite()
    assert.equal((writes[0] as [string, { expected_revision: number }])[0], 'revision_publish')
    assert.equal((writes[0] as [string, { expected_revision: number }])[1].expected_revision, 4)
    assert.equal(view.state.detail.value.id, batch.id)
    assert.equal(view.state.detail.value.split_parts[0].status, 'published')
  } finally { view.stop() }
})

test('late title response from the previous KB cannot overwrite current titles', async () => {
  let releaseOld!: (titles: Record<string, string>) => void
  const view = mountSetup({
    list: async () => [],
    documentTitles: async (kb: string) => {
      if (kb === 'kb-a') return new Promise(resolve => { releaseOld = resolve })
      return { 'doc-b': 'B' }
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    const old = view.state.loadTitles(['doc-a'])
    view.state.kb.value = 'kb-b'; await vue.nextTick()
    await view.state.loadTitles(['doc-b'])
    releaseOld({ 'doc-a': 'A' }); await old; await vue.nextTick()
    assert.equal(view.state.titles.value.get('doc-b'), 'B')
    assert.equal(view.state.titles.value.has('doc-a'), false)
  } finally { view.stop() }
})

test('late list response from the previous KB cannot replace current records', async () => {
  let releaseOld!: (rows: unknown[]) => void
  const view = mountSetup({
    list: async (kb: string, _kind: string, _page: number, id?: string) => {
      if (!id && kb === 'kb-a') return new Promise(resolve => { releaseOld = resolve })
      if (!id && kb === 'kb-b') return [{ id: 'new-record', revision: 1, status: 'draft' }]
      return []
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    assert.equal(typeof releaseOld, 'function')
    view.state.kb.value = 'kb-b'; await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.records.value[0]?.id, 'new-record')
    releaseOld([{ id: 'old-record', revision: 1, status: 'draft' }]); await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.records.value[0]?.id, 'new-record')
  } finally { view.stop() }
})

test('late list response from the previous business tab cannot replace current records', async () => {
  let releaseOld!: (rows: unknown[]) => void
  const props: { section: 'feedback-governance' } = { section: 'feedback-governance' }
  const view = mountSetup({
    list: async (_kb: string, kind: string, _page: number, id?: string) => {
      if (!id && kind === 'feedback') return new Promise(resolve => { releaseOld = resolve })
      if (!id && kind === 'guidance') return [{ id: 'guidance-record', revision: 1, status: 'active' }]
      return []
    },
  }, {}, props)
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    assert.equal(typeof releaseOld, 'function')
    view.state.feedbackTab.value = 'guidance'; await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.records.value[0]?.id, 'guidance-record')
    releaseOld([{ id: 'old-feedback', revision: 1, status: 'pending' }]); await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.records.value[0]?.id, 'guidance-record')
  } finally { view.stop() }
})

test('business records use the native workbench list skeleton', () => {
  const file = readFileSync(new URL('./BusinessView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(template.includes('class="records-panel workspace-list-panel"'), 'records panel must be a transparent native list panel')
  assert.ok(template.includes('class="workspace-list-head"'), 'records need a sticky column header')
  assert.ok(template.includes('class="workspace-list-row"'), 'records render as grid rows')
  assert.ok(template.includes('workspace-cell workspace-cell-main'), 'records keep a flexible primary cell')
  assert.ok(!template.includes('class="record-card"'), 'the old card-like button list must be gone')
  assert.ok(template.includes('class="workspace-compact-meta"'), 'narrow layouts need the compact metadata fallback')
})

test('relation detail opens the named endpoint family without following its new published head', async () => {
  const view=mountRelation('notice-a')
  try {
    view.state.kb.value='kb-a';await vue.nextTick()
    await view.state.openRecord(supplement)
    const ends=view.state.familyEndpoints.value
    assert.deepEqual(ends.map((x:{id:string})=>x.id),['notice-a','policy-b'])
    view.state.openEndpointFamily(ends[1])
    assert.deepEqual(view.events.at(-1),['family','policy-b','kb-a'])
    view.state.openEndpointFamily(ends[1])
    assert.equal(view.events.filter(e=>e[0]==='family').length,1)
    view.state.detail.value={...supplement,target_knowledge_base_id:'kb-b'}
    assert.deepEqual(view.state.familyEndpoints.value.map((x:{id:string})=>x.id),['notice-a'])
    view.state.pending.value={intent:{action:'relation_confirm'}}
    view.state.openEndpointFamily(view.state.familyEndpoints.value[0])
    assert.equal(view.events.filter(e=>e[0]==='family').length,1)
  } finally {view.stop()}
})

test('opening an endpoint family keeps an unsaved clause decision on the original relation', async () => {
  const view = mountRelation('notice-a')
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick()
    await view.state.openRecord(supplement)
    const endpoint = view.state.familyEndpoints.value[1]
    const original = view.state.detail.value
    for (const draft of [view.state.clauseDecision, view.state.clauseDecisionNote]) {
      draft.value = 'unsaved clause input'
      view.state.openEndpointFamily(endpoint)
      await vue.nextTick()
      assert.equal(view.events.some(e => e[0] === 'family'), false)
      assert.equal(view.state.detail.value, original)
      assert.equal(draft.value, 'unsaved clause input')
      draft.value = ''
    }
    assert.deepEqual(view.warnings, Array(2).fill(translate('common.unsavedChanges.title')))
    view.state.openEndpointFamily(endpoint)
    assert.deepEqual(view.events.at(-1), ['family', 'policy-b', 'kb-a'])
  } finally { view.stop() }
})

test('a document revision drawer reads only its document, never the outer deep-linked record', async () => {
  const calls:unknown[][]=[]
  const doc={id:'doc-a',title:'A'}
  const view=mountSetup({documentRecords:async(...args:unknown[])=>{calls.push(args);return []}},
    {},{section:'revisions',scope:'kb-a',document:doc},undefined,{kb:'kb-a',view:'revisions',record:'outer-record'})
  try {
    view.state.kb.value='kb-a';await vue.nextTick();await new Promise(resolve=>setTimeout(resolve,0))
    assert.ok(calls.length>0)
    assert.ok(calls.every(args=>args[0]==='kb-a' && args[1]==='doc-a' && args[2]==='revision' && !args[4]))
  } finally {view.stop()}
})

test('a revision bookmark can use its resolved default library but not a mismatched explicit library', async () => {
  for (const explicitScope of [undefined, 'other-kb']) {
    const opened: string[]=[]
    const view=mountSetup({list:async(_kb:string,_kind:string,_page:number,id:string)=>{
      if(id)opened.push(id)
      return id?[{id,revision:1,status:'draft'}]:[]
    }},{},{section:'revisions',scope:'kb-a'},undefined,{kb:explicitScope,view:'revisions',record:'legacy-revision'})
    try {
      view.state.kb.value='kb-a';await vue.nextTick();await new Promise(resolve=>setTimeout(resolve,0))
      assert.deepEqual(opened,explicitScope?[]:['legacy-revision'])
    } finally {view.stop()}
  }
})
