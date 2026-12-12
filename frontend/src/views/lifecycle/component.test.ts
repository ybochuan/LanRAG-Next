import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { parse } from '@vue/compiler-sfc'
import ts from 'typescript'
import * as vue from 'vue'
import { translate } from '../../test-utils/i18n'
import * as model from './model'
import { taskQueueReasonKey } from './taskQueueReasons'
import * as businessModel from '../business/model'
import { readerRoute } from '../document-reader/model'
import { nativeKnowledgeLocation } from '../../router/documentLocations'
import type { WorkbenchReturn } from '@/stores/documentReader'

function mountSetup(api: Record<string, unknown>, routeQuery: Record<string, string> = {}, knowledgeBases: { id: string; name: string; type?: string }[] = [{ id: 'kb', name: '测试库' }], returning?: WorkbenchReturn, lite = false) {
  const scope = vue.effectScope()
  const route = vue.reactive({ query: routeQuery, hash: '#panel', fullPath: '/platform/documents?kb=kb#panel' })
  const captured: WorkbenchReturn[] = []
  const pushes: unknown[] = []
  const marks: unknown[][] = []
  const tagCalls: unknown[][] = []
  const warnings: string[] = []
  const guards: ((to: { name: string }) => boolean)[] = []
  let mount: (() => Promise<void>) | undefined
  let unmount: (() => void) | undefined
  const router = {
    options: { history: { state: {}, replace: (...args: unknown[]) => marks.push(args) } },
    push: async (to: unknown) => { pushes.push(to) },
    replace: async (to: unknown) => { pushes.push(to) },
    resolve: () => ({ fullPath: route.fullPath }),
  }
  const source = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
  const modules: Record<string, unknown> = {
    vue: { ...vue, onMounted(callback: () => Promise<void>) { mount = callback }, onBeforeUnmount(callback: () => void) { unmount = callback } },
    'vue-router': { useRoute:()=>route, useRouter:()=>router, onBeforeRouteLeave: (guard: typeof guards[number]) => guards.push(guard), onBeforeRouteUpdate(){} },
    'tdesign-vue-next': { MessagePlugin: { warning: (value: string) => warnings.push(value) } },
    '@/api/business': { list: async () => [], revisionImpact: async () => ({ items: [], total: 0 }), ...api },
    '@/api/lineage': { loadLineageGraph: api.loadLineageGraph },
    '@/api/modelSupervisor': { isPackagedDesktop: () => lite },
    '../feedback/model': {},
    '../business/model': businessModel,
    './taskQueueReasons': { taskQueueReasonKey },
    '@/api/knowledge-base': { listKnowledgeBases: async () => ({ success: true, data: knowledgeBases }), getKnowledgeDetails: api.getKnowledgeDetails, reparseKnowledge: api.reparseKnowledge },
    '@/utils/confirm': { confirmAction: api.confirmAction ?? (async () => false) },
    '@/api/lifecycle': {
      overview: async () => ({
        counts: {}, total: 0, page: 1, page_size: 20, documents: [],
        rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb' }, revision: 0 },
        rule_revision: 0, can_write: true,
      }),
      reviews: async () => ({ alerts: [], truncated: false }),
      ...api,
    },
    './SupplementEditor.vue': {},
    '@/api/attachmentWorkbench': {
      updateAttachment: async (...args: unknown[]) => { tagCalls.push(args); return { tag_state: 'applied' } },
      attachmentTasks: async () => ({
        documents: [{ parent_id: 'parent-doc', parent_title: '主件', parent_file_name: 'main.docx', count: 1, items: [{ id: 'annex-1', title: '中文名', native_title: 'annex-01.docx', file_name: 'annex-01.docx', display_name: '中文名', mapping_status: 'candidate', reference_title: '附件1', reference_location: '第一条', title_state: '', tag_state: 'pending', reasons: ['name_review', 'mapping_review'] }] }],
        total: 1,
        truncated: false,
      }),
    },
    '@/stores/auth': { useAuthStore: () => ({ effectiveTenantId: 7 }) },
    '@/stores/documentReader': {
      useDocumentReaderStore: () => ({
        captureWorkbench: (snapshot: WorkbenchReturn) => { captured.push(snapshot); return 'return-id' },
        takeWorkbench: () => returning,
      }),
      workbenchTarget: (query: object, hash: string) => ({ name:'documents', query, hash }),
    },
    '../document-reader/model': { readerRoute },
    '@/router/documentLocations': { nativeKnowledgeLocation },
    'vue-i18n': { useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => translate(key, params), locale: { value: 'zh-CN' } }) },
    './model': model,
  }
  const state = scope.run(() => new Function('require', 'defineProps', 'setInterval', 'clearInterval', 'window', 'document', 'exports', `${code}\nreturn {syncScopeQuery,canReadGovernanceHealth,governanceHeaderIssue,acceptHealthSnapshot,governanceSection,showGovernanceSection,workspaceView,primaryWorkspace,feedbackSection,openWorkspaceTab,showFeedbackSection,visibleWorkspaceTabs,visibleDetailGroups,openCurrentVersionCorrections,kb,tab,data,busy,error,reviewItems,reviewError,reviewBusy,reviewsLoaded,taskQueuesLoaded,taskBusy,taskCleanupItems,taskCleanupPage,taskCleanupError,taskFeedbackItems,taskFeedbackPage,taskFeedbackHasMore,taskFeedbackError,taskRevisionItems,taskRevisionPage,taskRevisionHasMore,taskRevisionError,taskQueues,loadTaskCleanup,loadTaskFeedback,loadTaskRevisions,loadTaskQueues,refreshTasks,retryTaskQueue,moveTaskQueue,openTaskRecord,attachmentTaskList,attachmentTaskError,attachmentTaskDocuments,taskReasonLabel,attachmentTaskSection,collapsedTaskSections,isTaskSectionCollapsed,toggleTaskSection,openPendingAttachment,loadOverview,loadReviews,loadAll,loadKnowledgeBases,filter,titleQuery,openDocument,openLinkedDocument,showWorkspace,submitDocument,reloadDocument,applyDateConflictDraft,dateForm,dateConflictDraft,documentConflict,detailError,openParseFailureInNative,canRetryNativeParse,retryNativeParse,retryingNativeParse,cleanupItems,cleanupFocusId,cleanupLocateMiss,isCleanupTarget,vFocusCleanupRecord,loadCleanup,confirmCleanup,cleanupPage,cleanupTotal,cleanupFilter,cleanupActionCount,cleanupSelected,cleanupSelectionCount,cleanupSelectable,cleanupPageAllSelected,cleanupPageIndeterminate,toggleCleanupSelection,toggleCleanupPageSelection,clearCleanupSelection,batchCleanup,allDocuments,loadMoreDocuments,documentPageError,nextDocumentPage,documentGroups,mainDocumentCount,attachmentCount,isDocumentExpanded,toggleDocument,loadDocumentAttachments,sortDocuments,attachmentMatchesQuery,ruleForm,ruleDirty,ruleOutdated,resetRuleForm,submitRules,navigateReader,openReader,detailCanWrite,detail,governanceSync,detailTab,selectedID,selectedKB,viewLocked,supplementBusy,attachmentTagBusy,resolveAttachmentTag};`)(
    (id: string) => modules[id], () => ({}), () => 0, () => {}, {}, { activeElement: null, querySelector: () => null }, {},
  ))
  return { state, route, captured, pushes, marks, warnings, guards, tagCalls, mount: () => mount?.(), unmount: () => unmount?.(), stop: () => scope.stop() }
}

test('detail 404 reports native parse failure only after matching the visible document', async () => {
  const calls: string[] = []
  const failed = { id: 'doc/failed', knowledge_base_id: 'kb', parse_status: 'failed' }
  const app = mountSetup({
    documentDetail: async () => { throw { $httpStatus: 404 } },
    getKnowledgeDetails: async (id: string) => { calls.push(id); return { success: true, data: failed } },
  })
  try {
    await app.state.openDocument(failed.id, 'Failed sample', 'life', 'kb')
    assert.equal(app.state.detailError.value, translate('workbench.errors.nativeParseFailed'))
    assert.deepEqual(calls, ['doc%2Ffailed'])
    app.state.openParseFailureInNative()
    assert.deepEqual(app.pushes, [nativeKnowledgeLocation('kb', failed.id)])
  } finally { app.stop() }
})

test('detail 404 with an authorized completed document offers only the unversioned reader until governance arrives', async () => {
  const native = { id: 'doc', knowledge_base_id: 'kb', parse_status: 'completed' }
  let status = 404
  let reads = 0
  const app = mountSetup({
    documentDetail: async () => {
      if (status !== 200) throw { $httpStatus: status }
      return { snapshot: { current: { state: 'pending' }, annotations: {} }, can_write: true }
    },
    getKnowledgeDetails: async () => { reads++; return { success: true, data: native } },
  }, { kb: 'kb' }, [{ id: 'kb', name: '测试库', type: 'document' }], undefined, true)
  try {
    await app.mount()
    await app.state.openDocument('doc', 'Sample', 'life', 'kb')
    assert.equal(app.state.detailError.value, '')
    assert.equal(app.state.detail.value, undefined)
    assert.equal(app.state.detailCanWrite.value, false)
    assert.equal(app.state.canRetryNativeParse.value, false)
    await app.state.submitDocument()
    await app.state.retryNativeParse()
    app.state.openParseFailureInNative()
    assert.deepEqual(app.pushes, [])
    await app.state.openReader()
    assert.deepEqual(app.pushes, [{ ...readerRoute({ kb: 'kb', id: 'doc' }), state: { readerOrigin: 'return-id' } }])
    assert.equal(app.captured[0]?.area, 'drawer')
    status = 403
    const reloading = app.state.reloadDocument()
    await app.state.openReader()
    await reloading
    await app.state.openReader()
    assert.equal(app.pushes.length, 1)
    assert.equal(app.state.detailError.value, translate('workbench.errors.readOnly'))
    status = 200
    await app.state.reloadDocument()
    assert.equal(app.state.detailCanWrite.value, true)
    assert.equal(app.state.detail.value.snapshot.current.state, 'pending')
    assert.equal(reads, 1)
  } finally { app.unmount(); app.stop() }
})

test('native-only detail has a sync notice and reader, not a governance editor or false error', () => {
  const source = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.template!.content
  assert.match(source, /v-if="detail \|\| nativeGovernancePending"[^>]*@click="openReader"/)
  assert.match(source, /v-if="detail"[^>]*@click="openCurrentVersionCorrections"/)
  assert.match(source, /<t-alert v-if="nativeGovernancePending" theme="info" role="status">[\s\S]*?workbench\.errors\.nativeGovernancePending[\s\S]*?@click="reloadDocument"/)
  assert.match(translate('workbench.errors.nativeGovernancePending'), /已解析.*治理.*同步/)
})

test('detail errors do not offer a reader for inaccessible, mismatched or unconfirmed documents', async () => {
  const same = { id: 'doc', knowledge_base_id: 'kb', parse_status: 'failed' }
  for (const scenario of [
    { status: 403, probe: false, get: async () => ({ success: true, data: same }), error: 'readOnly' },
    { status: 503, probe: false, get: async () => ({ success: true, data: same }), error: 'unavailable' },
    { status: 404, probe: true, get: async () => { throw { $httpStatus: 403 } }, error: 'notFound' },
    { status: 404, probe: true, get: async () => ({ success: true, data: { ...same, id: 'other' } }), error: 'notFound' },
    { status: 404, probe: true, get: async () => ({ success: true, data: { ...same, knowledge_base_id: 'other' } }), error: 'notFound' },
    { status: 404, probe: true, get: async () => { throw { $httpStatus: 404 } }, error: 'notFound' },
    { status: 404, probe: true, get: async () => { throw new Error('timeout') }, error: 'unavailable' },
    { status: 404, probe: true, get: async () => ({ success: false, data: { ...same, parse_status: 'completed' } }), error: 'notFound' },
    { status: 404, probe: true, get: async () => ({ success: true, data: { ...same, parse_status: 'completed', knowledge_base_id: 'other' } }), error: 'notFound' },
    { status: 404, probe: true, get: async () => ({ success: true, data: { ...same, parse_status: 'completed', id: 'other' } }), error: 'notFound' },
  ]) {
    let probes = 0
    const app = mountSetup({
      documentDetail: async () => { throw { $httpStatus: scenario.status } },
      getKnowledgeDetails: async () => { probes++; return scenario.get() },
    })
    try {
      await app.state.openDocument('doc', 'Test sample', 'life', 'kb')
      assert.equal(probes, Number(scenario.probe))
      assert.equal(app.state.detailError.value, translate(`workbench.errors.${scenario.error}`))
      app.state.openParseFailureInNative()
      await app.state.openReader()
      assert.deepEqual(app.pushes, [])
    } finally { app.stop() }
  }
})

test('detail 404 maps a still-processing native document to parse-in-progress, not not found', async () => {
  for (const parseStatus of ['processing', 'pending']) {
    const app = mountSetup({
      documentDetail: async () => { throw { $httpStatus: 404 } },
      getKnowledgeDetails: async () => ({ success: true, data: { id: 'doc', knowledge_base_id: 'kb', parse_status: parseStatus } }),
    })
    try {
      await app.state.openDocument('doc', 'Parsing sample', 'life', 'kb')
      assert.equal(app.state.detailError.value, translate('workbench.errors.nativeParseProcessing'))
      app.state.openParseFailureInNative()
      await app.state.openReader()
      assert.deepEqual(app.pushes, [])
    } finally { app.stop() }
  }
})

for (const status of ['failed', 'completed']) test('a delayed native ' + status + ' response cannot replace the error for another document', async () => {
  let resolveNative!: (response: object) => void
  let probes = 0
  const nativePending = new Promise<object>(resolve => { resolveNative = resolve })
  const app = mountSetup({
    documentDetail: async (_kb: string, id: string) => { throw { $httpStatus: id === 'old' ? 404 : 403 } },
    getKnowledgeDetails: () => { probes++; return nativePending },
  })
  try {
    const old = app.state.openDocument('old', 'Old', 'life', 'kb')
    await new Promise<void>(resolve => setImmediate(resolve))
    await app.state.openDocument('new', 'New', 'life', 'kb')
    resolveNative({ success: true, data: { id: 'old', knowledge_base_id: 'kb', parse_status: status } })
    await old
    await app.state.openReader()
    assert.deepEqual(app.pushes, [])
    assert.equal(probes, 1)
    assert.equal(app.state.detailError.value, translate('workbench.errors.readOnly'))
  } finally { app.stop() }
})

const failedSample = { id: 'failed/file', knowledge_base_id: 'kb', parse_status: 'failed' }
function mountParseRecovery(api: Record<string, unknown> = {}, lite = true, type = 'document') {
  return mountSetup({
    documentDetail: async () => { throw { $httpStatus: 404 } },
    getKnowledgeDetails: async () => ({ success: true, data: failedSample }),
    confirmAction: async () => true,
    ...api,
  }, { kb: 'kb' }, [{ id: 'kb', name: 'A', type }, { id: 'other', name: 'B', type: 'document' }], undefined, lite)
}
async function openFailedSample(app: ReturnType<typeof mountSetup>) {
  await app.state.loadKnowledgeBases()
  await app.state.loadOverview()
  await app.state.openDocument(failedSample.id, 'Failed sample', 'life', 'kb')
}

test('retry confirms then posts exactly once for the current failed native document', async () => {
  const calls: unknown[][] = []
  let done!: (result: unknown) => void
  const pending = new Promise(resolve => { done = resolve })
  const app = mountParseRecovery({ reparseKnowledge: (...args: unknown[]) => { calls.push(args); return pending } })
  try {
    await openFailedSample(app)
    assert.equal(app.state.canRetryNativeParse.value, true)
    const first = app.state.retryNativeParse()
    await new Promise<void>(resolve => setImmediate(resolve))
    assert.equal(app.state.retryingNativeParse.value, true)
    await app.state.retryNativeParse()
    assert.deepEqual(calls, [['failed%2Ffile']])
    done({ success: true, data: { ...failedSample, parse_status: 'pending' } })
    await first
    assert.equal(app.state.detailError.value, translate('knowledgeBase.rebuildSubmitted'))
    assert.equal(app.state.canRetryNativeParse.value, false)
    app.state.openParseFailureInNative()
    assert.deepEqual(app.pushes, [nativeKnowledgeLocation('kb', failedSample.id)])
  } finally { app.unmount(); app.stop() }
})

test('read-only, non-Lite and FAQ views only retain the native link', async () => {
  for (const [lite, type, writable] of [[true, 'document', false], [false, 'document', true], [true, 'faq', true]] as const) {
    const app = mountParseRecovery({}, lite, type)
    try {
      await openFailedSample(app)
      app.state.data.value.can_write = writable
      assert.equal(app.state.canRetryNativeParse.value, false)
      app.state.openParseFailureInNative()
      assert.deepEqual(app.pushes, [nativeKnowledgeLocation('kb', failedSample.id)])
    } finally { app.unmount(); app.stop() }
  }
})

test('cancel or a changed document during confirmation never posts a reparse', async () => {
  for (const outcome of ['cancel', 'switch', 'unmount'] as const) {
    let answer!: (value: boolean) => void
    let posts = 0
    const app = mountParseRecovery({
      confirmAction: () => new Promise<boolean>(resolve => { answer = resolve }),
      reparseKnowledge: () => { posts++; return { success: true } },
    })
    try {
      await openFailedSample(app)
      const task = app.state.retryNativeParse()
      if (outcome === 'switch') await app.state.openDocument('other-id', 'Other', 'life', 'kb')
      if (outcome === 'unmount') app.unmount()
      answer(outcome !== 'cancel')
      await task
      assert.equal(posts, 0, outcome)
    } finally { app.unmount(); app.stop() }
  }
})

test('fresh native status changed, moved, or forbidden stops before a POST', async () => {
  for (const native of [
    () => ({ success: true, data: { ...failedSample, parse_status: 'processing' } }),
    () => ({ success: true, data: { ...failedSample, knowledge_base_id: 'other' } }),
    () => { throw { $httpStatus: 403 } },
  ]) {
    let reads = 0
    let posts = 0
    const app = mountParseRecovery({
      getKnowledgeDetails: async () => ++reads === 1 ? { success: true, data: failedSample } : native(),
      reparseKnowledge: () => { posts++; return { success: true } },
    })
    try {
      await openFailedSample(app)
      await app.state.retryNativeParse()
      assert.equal(reads, 2)
      assert.equal(posts, 0)
      assert.equal(app.state.detailError.value, translate('workbench.errors.nativeReparseNotCurrent'))
      assert.equal(app.state.canRetryNativeParse.value, false)
    } finally { app.unmount(); app.stop() }
  }
})

test('a late successful POST cannot overwrite a newly opened document’s details', async () => {
  let finish!: (result: unknown) => void
  const pending = new Promise(resolve => { finish = resolve })
  const app = mountParseRecovery({
    documentDetail: async (_kb: string, id: string) => { throw { $httpStatus: id === failedSample.id ? 404 : 403 } },
    reparseKnowledge: () => pending,
  })
  try {
    await openFailedSample(app)
    const submit = app.state.retryNativeParse()
    await new Promise<void>(resolve => setImmediate(resolve))
    await app.state.openDocument('other-id', 'Other', 'life', 'kb')
    finish({ success: true, data: { ...failedSample, parse_status: 'pending' } })
    await submit
    assert.equal(app.state.detailError.value, translate('workbench.errors.readOnly'))
  } finally { app.unmount(); app.stop() }
})

test('an unconfirmed POST tells the user to refresh and does not auto-retry', async () => {
  let posts = 0
  const app = mountParseRecovery({ reparseKnowledge: () => { posts++; throw new Error('connection lost') } })
  try {
    await openFailedSample(app)
    await app.state.retryNativeParse()
    await app.state.retryNativeParse()
    assert.equal(posts, 1)
    assert.equal(app.state.detailError.value, translate('workbench.errors.nativeReparseVerify'))
    assert.equal(app.state.canRetryNativeParse.value, false)
    await app.state.reloadDocument()
    assert.equal(app.state.canRetryNativeParse.value, true)
  } finally { app.unmount(); app.stop() }
})

test('search, library changes and unmount abort superseded Overview requests', async () => {
  const calls: { kb: string; title: string; signal?: AbortSignal }[] = []
  const app = mountSetup({
    overview: (kb: string, _page: number, _state: string, title: string, _size: number, _sort: unknown, _groups: unknown, signal?: AbortSignal) => {
      calls.push({ kb, title, signal })
      return new Promise((_, reject) => signal?.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true }))
    },
  }, { kb: 'kb' }, [{ id: 'kb', name: 'A' }, { id: 'other', name: 'B' }])
  try {
    await app.state.loadKnowledgeBases()
    await vue.nextTick()
    assert.equal(calls.length, 1)
    assert.equal(calls[0]?.signal?.aborted, false)
    app.state.titleQuery.value = 'new'
    await vue.nextTick()
    assert.equal(calls[0]?.signal?.aborted, true, 'old request stops before the debounce fires')
    assert.equal(calls.length, 1)
    void app.state.loadOverview()
    assert.equal(calls[1]?.title, 'new')
    assert.equal(calls[1]?.signal?.aborted, false)
    app.state.kb.value = 'other'
    await vue.nextTick()
    assert.equal(calls[1]?.signal?.aborted, true)
    assert.equal(calls[2]?.kb, 'other')
    assert.equal(calls[2]?.signal?.aborted, false)
    assert.equal(app.state.error.value, '')
    app.unmount()
    assert.equal(calls[2]?.signal?.aborted, true)
  } finally { app.unmount(); app.stop() }
})

test('starting a new search aborts an in-flight page without showing a page error', async () => {
  let nextPageSignal: AbortSignal | undefined
  const app = mountSetup({
    overview: async (_kb: string, page: number, _state: string, _title: string, _size: number, _sort: unknown, _groups: unknown, signal?: AbortSignal) => {
      if (page === 1) return {
        page, page_size: 35, total: 36, list_mode: 'main', can_write: true,
        rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb' }, revision: 0 },
        rule_revision: 0, documents: Array.from({ length: 35 }, (_, i) => ({ document_id: 'doc-' + i, annotations: {} })),
      }
      nextPageSignal = signal
      return new Promise((_, reject) => signal?.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true }))
    },
  })
  try {
    await app.state.loadKnowledgeBases()
    await new Promise<void>(resolve => setImmediate(resolve))
    const page = app.state.loadMoreDocuments()
    assert.equal(nextPageSignal?.aborted, false)
    app.state.titleQuery.value = 'replacement'
    await vue.nextTick()
    assert.equal(nextPageSignal?.aborted, true)
    await page
    assert.equal(app.state.documentPageError.value, '')
  } finally { app.unmount(); app.stop() }
})

test('return fetches the recorded sort and v2 filters from page one without an interim request', async () => {
  const origin = mountSetup({}, { kb: 'kb', title: 'manual' })
  try {
    origin.state.kb.value = 'kb'
    await vue.nextTick()
    await origin.state.navigateReader({ left: { kb: 'kb', id: 'doc' }, source: { kind: 'document' } }, 'drawer')
    const groups = { ordinary: ['ordinary'], state: ['active'] }
    const snapshot: WorkbenchReturn = { ...origin.captured[0]!, tagGroups: groups, sort: { key: 'state', direction: -1 }, pages: 1 }
    const requests: unknown[][] = []
    const returned = mountSetup({
      overview: async (...args: unknown[]) => { requests.push(args); return { documents: [], total: 0 } },
    }, { kb: 'kb', title: 'manual' }, undefined, snapshot)
    try {
      await returned.mount()
      assert.deepEqual(requests.map(args => args.slice(0, 7)), [['kb', 1, '', 'manual', 35, { by: 'state', order: 'desc' }, groups]])
    } finally { returned.stop() }
  } finally { origin.stop() }
})

test('short reader returns recheck only the first and last list pages', async () => {
  const query = { kb: 'kb' }
  const total = 1100
  const rows = (page: number) => Array.from({ length: 35 }, (_, i) => ({
    document_id: 'doc-' + page + '-' + i, title: 'Title', annotations: {},
  }))
  const payload = (page: number) => ({
    page, page_size: 35, total, list_mode: 'main', can_write: true,
    rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb' }, revision: 0 },
    rule_revision: 0, documents: rows(page),
  })
  const origin = mountSetup({ overview: async (_scope: string, page: number) => payload(page) }, query)
  try {
    await origin.state.loadKnowledgeBases()
    await vue.nextTick()
    let previousDepth = 1
    for (const depth of [2, 10, 30]) {
      for (let page = previousDepth; page < depth; page++) await origin.state.loadMoreDocuments()
      previousDepth = depth
      await origin.state.navigateReader({ left: { kb: 'kb', id: 'doc' }, source: { kind: 'document' } }, 'drawer')
      const snapshot = origin.captured.at(-1)!
      assert.equal(snapshot.pages, depth)
      for (const mode of ['valid', 'changed', 'forbidden', 'expired'] as const) {
        if (depth !== 10 && mode !== 'valid') continue
        const requests: number[] = []
        const candidate = mode === 'expired' && snapshot.listWindow
          ? { ...snapshot, listWindow: { ...snapshot.listWindow, loadedAt: 1 } }
          : snapshot
        const returned = mountSetup({
          overview: async (_scope: string, page: number) => {
            requests.push(page)
            if (page === depth && requests.length === 2 && mode === 'forbidden') throw { $httpStatus: 403 }
            const result = payload(page)
            if (page === depth && mode === 'changed') result.documents[0]!.document_id = 'replacement'
            return result
          },
        }, query, undefined, candidate)
        try {
          await returned.mount()
          await new Promise<void>(resolve => setImmediate(resolve))
          if (mode === 'forbidden') {
            assert.deepEqual(requests, [1, depth])
            assert.deepEqual(returned.state.allDocuments.value, [])
          } else {
            const sequence = Array.from({ length: depth }, (_, i) => i + 1)
            assert.deepEqual(requests, mode === 'valid' ? [1, depth] : mode === 'changed' ? [1, depth, ...sequence.slice(1)] : sequence)
            assert.equal(returned.state.allDocuments.value.length, 35 * depth)
            assert.equal(returned.state.nextDocumentPage.value, depth + 1)
          }
        } finally { returned.stop() }
      }
    }
  } finally { origin.stop() }
})

test('a missing explicit library never falls back to another library', async () => {
  const view = mountSetup({ overview: async () => assert.fail('unexpected overview') }, { kb: 'unavailable', document: 'doc' })
  try {
    await view.state.loadKnowledgeBases()
    assert.equal(view.state.kb.value, '')
    assert.equal(view.state.selectedID.value, '')
  } finally { view.stop() }
})

test('reader captures the origin route and the supplied comparison, then honors dirty and lock state', async () => {
  const view = mountSetup({}, { kb: 'kb', view: 'families' })
  try {
    view.state.kb.value = 'kb'; await vue.nextTick()
    view.state.selectedID.value = 'unrelated-drawer'; view.state.selectedKB.value = 'kb'; view.state.detailTab.value = 'audit'
    const request = { left: { kb: 'kb', id: 'old' }, right: { kb: 'elsewhere', id: 'new' }, source: { kind: 'family', family: 'family', record: 'replacement' } } as const
    view.state.viewLocked.value = true
    assert.equal(view.guards[0]!({ name: 'document-reader' }), false)
    await view.state.navigateReader(request, 'main')
    view.state.viewLocked.value = false
    view.state.dateConflictDraft.value = { effective_until: '2026-11-25T15:00' }
    await view.state.navigateReader(request, 'main')
    assert.equal(view.captured.length, 0)
    assert.equal(view.warnings.length, 1)
    assert.equal(view.state.dateConflictDraft.value.effective_until, '2026-11-25T15:00')
    view.state.dateConflictDraft.value = undefined
    await view.state.navigateReader(request, 'main')
    assert.equal(view.captured.length, 1)
    const capture = view.captured[0]!
    assert.deepEqual(capture.left, request.left)
    assert.deepEqual(capture.right, request.right)
    assert.equal(capture.area, 'main')
    assert.deepEqual(capture.document, { id: 'unrelated-drawer', kb: 'kb', tab: 'audit', scroll: 0, activityPage: 1 })
    assert.deepEqual(capture.target, { name: 'documents', query: view.route.query, hash: '#panel' })
    assert.deepEqual(view.marks, [[view.route.fullPath, { readerReturn: 'return-id' }]])
    assert.deepEqual(view.pushes, [{ ...readerRoute(request.left, request.right), state: { readerOrigin: 'return-id' } }])
  } finally { view.stop() }
})

test('late overview response from previous KB cannot replace current data', async () => {
  let releaseOld!: (value: unknown) => void
  const view = mountSetup({
    overview: async (kb: string) => {
      if (kb === 'kb-a') return new Promise(resolve => { releaseOld = resolve })
      return {
        counts: {}, total: 0, page: 1, page_size: 20, documents: [],
        rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb-b' }, revision: 0 },
        rule_revision: 0, can_write: false,
      }
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    assert.equal(typeof releaseOld, 'function')
    view.state.kb.value = 'kb-b'; await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.data.value?.can_write, false)
    releaseOld({
      counts: {}, total: 0, page: 1, page_size: 20, documents: [],
      rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb-a' }, revision: 0 },
      rule_revision: 0, can_write: true,
    })
    await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.data.value?.can_write, false)
  } finally { view.stop() }
})

test('late reviews response from previous KB cannot replace current reviews', async () => {
  let releaseOld!: (value: unknown) => void
  const view = mountSetup({
    reviews: async (kb: string) => {
      if (kb === 'kb-a') return new Promise(resolve => { releaseOld = resolve })
      return { alerts: [{ alert_id: 'new', document_id: 'new-doc', review_due: '2026-01-01T00:00:00Z', delivery_state: 'pending' }], truncated: false }
    },
  })
  try {
    view.state.kb.value = 'kb-a'; await vue.nextTick(); await vue.nextTick()
    view.state.tab.value = 'reviews'; await vue.nextTick(); await vue.nextTick()
    assert.equal(typeof releaseOld, 'function')
    view.state.kb.value = 'kb-b'; await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.reviewItems.value[0]?.alert_id, 'new')
    releaseOld({ alerts: [{ alert_id: 'old', document_id: 'old-doc', review_due: '2026-01-01T00:00:00Z', delivery_state: 'pending' }], truncated: false })
    await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.reviewItems.value[0]?.alert_id, 'new')
  } finally { view.stop() }
})

test('review tab loads attachment tasks alongside document reminders', async () => {
  const view = mountSetup({
    reviews: async () => ({ alerts: [{ alert_id: 'due-1', document_id: 'doc-1', review_due: '2026-01-01T00:00:00Z', delivery_state: 'pending' }], truncated: false }),
  })
  try {
    view.state.kb.value = 'kb'; await vue.nextTick(); await vue.nextTick()
    view.state.tab.value = 'reviews'; await vue.nextTick(); await vue.nextTick()
    assert.equal(view.state.reviewItems.value[0]?.alert_id, 'due-1')
    assert.equal(view.state.attachmentTaskList.value?.total, 1)
    assert.equal(view.state.attachmentTaskDocuments.value[0]?.items[0]?.reasons.includes('mapping_review'), true)
    assert.equal(view.state.taskReasonLabel('name_review'), translate('workbench.reviews.attachment.reasonName'))
  } finally { view.stop() }
})

test('attachment tag tasks can be retried and ignored from the review tab', async () => {
  const view = mountSetup({})
  try {
    view.state.kb.value = 'kb'; await vue.nextTick(); await vue.nextTick()
    view.state.tab.value = 'reviews'; await vue.nextTick(); await vue.nextTick()
    const group = view.state.attachmentTaskDocuments.value[0]!
    const item = group.items[0]!
    assert.equal(item.tag_state, 'pending')
    assert.equal(view.state.taskReasonLabel('tag_pending'), translate('workbench.reviews.attachment.reasonTagPending'))
    await view.state.resolveAttachmentTag(group, item, 'tag_retry')
    assert.equal(view.tagCalls.length, 1)
    const [kbArg, docArg, actionArg, revisionArg, businessArg] = view.tagCalls[0] as [string, string, string, number, { parent_id: string; attachment_id: string }]
    assert.equal(kbArg, 'kb')
    assert.equal(docArg, 'parent-doc')
    assert.equal(actionArg, 'tag_retry')
    assert.equal(revisionArg, 0)
    assert.deepEqual(businessArg, { parent_id: 'parent-doc', attachment_id: 'annex-1' })
    assert.equal(view.state.attachmentTagBusy.value, '')
  } finally { view.stop() }
})

test('task center loads each source independently and links back to its queue', async () => {
  let cleanupAllowed = false
  const feedback = { id: 'feedback-1', revision: 1, status: 'pending_review', topic: '反馈主题', submitted_at: '2026-01-02T00:00:00Z' }
  const revision = { id: 'revision-1', revision: 1, status: 'pending_review', split_title: '拆分提案', effective_at: '2026-01-03T00:00:00Z' }
  const view = mountSetup({
    cleanupList: async () => {
      if (!cleanupAllowed) throw new Error('cleanup down')
      return { tasks: [{ document_id: 'doc-1', title: '待清理文档', effective_status: 'failed', can_confirm: true, cleanup_due_at: '2026-01-04T00:00:00Z' }], total: 1 }
    },
    list: async (_kb: string, kind: string) => kind === 'feedback' ? [feedback] : [revision],
  }, { kb: 'kb', tab: 'reviews' })
  try {
    await view.state.loadKnowledgeBases(); await vue.nextTick(); await new Promise(resolve => setTimeout(resolve, 0))
    await Promise.allSettled([view.state.loadTaskCleanup(1), view.state.loadTaskFeedback(1), view.state.loadTaskRevisions(1)])
    assert.equal(view.state.taskCleanupError.value, translate('workbench.tasks.cleanupError'))
    assert.equal(view.state.taskFeedbackItems.value.length, 1)
    assert.equal(view.state.taskRevisionItems.value.length, 1)
    const queues = view.state.taskQueues.value
    assert.equal(queues[1]?.items[0]?.title, '反馈主题')
    assert.ok((queues[1]?.items[0]?.actions.length ?? 0) > 0, 'feedback cards expose the actions allowed by the current persona')
    assert.equal(queues[2]?.items[0]?.title, '拆分提案')
    cleanupAllowed = true
    view.state.retryTaskQueue('cleanup'); await vue.nextTick(); await new Promise(resolve => setTimeout(resolve, 0))
    assert.equal(view.state.taskCleanupItems.value[0]?.document_id, 'doc-1')
    assert.equal(view.state.taskCleanupError.value, '')
    await view.state.openTaskRecord('feedback', queues[1]!.items[0]!)
    assert.deepEqual(view.pushes.at(-1), { name: 'documents', query: { kb: 'kb', view: 'feedback-materials', feedbackTab: 'review', record: 'feedback-1' } })
  } finally { view.stop() }
})

test('to-do sections collapse like native resource group headers', () => {
  const view = mountSetup({})
  try {
    assert.equal(view.state.isTaskSectionCollapsed('attachments'), false)
    assert.equal(view.state.isTaskSectionCollapsed('reviews'), false)
    view.state.toggleTaskSection('attachments')
    assert.equal(view.state.isTaskSectionCollapsed('attachments'), true)
    assert.equal(view.state.isTaskSectionCollapsed('reviews'), false)
    view.state.toggleTaskSection('attachments')
    assert.equal(view.state.isTaskSectionCollapsed('attachments'), false)
    view.state.toggleTaskSection('reviews')
    assert.equal(view.state.isTaskSectionCollapsed('reviews'), true)
  } finally { view.stop() }
  const template = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.template?.content ?? ''
  assert.ok(template.includes('class="task-section-header" role="button" tabindex="0"'), 'section headers must be native-style toggle rows')
  assert.ok(template.includes(':aria-expanded="!isTaskSectionCollapsed(\'attachments\')"'), 'the attachment section must expose its expanded state')
  assert.ok(template.includes(':aria-expanded="!isTaskSectionCollapsed(\'reviews\')"'), 'the review section must expose its expanded state')
  assert.ok(template.includes('aria-controls="attachment-task-body"') && template.includes('aria-controls="review-task-body"'), 'each toggle must point at its body')
  assert.ok(template.includes('class="task-section-toggle"') && template.includes("name=\"chevron-down\""), 'the toggle must use the native chevron affordance')
  assert.ok(template.includes(':inert="isTaskSectionCollapsed(\'attachments\')"'), 'collapsed content must leave the tab order')
})

test('revision impact uses the server total and opens the original scoped relation', async () => {
  const calls: unknown[][] = []
  const basis = {
    basis_document_id: 'b-old', basis_title: 'B old', basis_version_id: 'v-b-old',
    replacement_document_id: 'b-new', replacement_title: 'B new', replacement_version_id: 'v-b-new',
    direction: 'outgoing', edge_type: 'related_to', review_reason: 'basis_version_changed',
  }
  const view = mountSetup({
    revisionImpact: async (kb: string, page: number) => {
      calls.push([kb, page])
      const second = page === 2
      return {
        total: 21,
        items: [{ ...basis, relation_id: second ? 'c-ref' : 'a-ref', document_id: second ? 'c' : 'a', document_title: second ? 'C' : 'A' }],
      }
    },
  }, { kb: 'kb', tab: 'reviews' })
  const impact = () => view.state.taskQueues.value.find((queue: { key: string }) => queue.key === 'revision-impact')
  try {
    await view.state.loadKnowledgeBases(); await vue.nextTick(); await new Promise(resolve => setTimeout(resolve, 0))
    assert.deepEqual(calls, [['kb', 1]])
    assert.equal(impact()?.total, 21)
    assert.equal(impact()?.hasMore, true)
    assert.equal(impact()?.items[0]?.title, 'A')
    assert.equal(impact()?.items[0]?.status, '依据版本已变化')
    assert.deepEqual(impact()?.items[0]?.impact, { ...basis, relation_id: 'a-ref', document_id: 'a', document_title: 'A' })
    view.state.moveTaskQueue('revision-impact', 1)
    await new Promise(resolve => setTimeout(resolve, 0))
    assert.deepEqual(calls, [['kb', 1], ['kb', 2]])
    assert.equal(impact()?.hasMore, false)
    assert.equal(impact()?.items[0]?.title, 'C')
    view.state.openTaskRecord('revision-impact', impact()!.items[0]!)
    assert.deepEqual(view.pushes.at(-1), {
      name: 'documents', query: { kb: 'kb', view: 'associations', relationEndpoint: 'c', record: 'c-ref' },
    })
  } finally { view.stop() }
})

test('route query seeds the list tab, state and title', () => {
  const view = mountSetup({}, { tab: 'reviews', state: 'active', title: '合同' })
  try {
    assert.equal(view.state.tab.value, 'reviews')
    assert.equal(view.state.filter.value, 'active')
    assert.equal(view.state.titleQuery.value, '合同')
  } finally { view.stop() }
})

test('same-page navigation and history restore the list tab and filters', async () => {
  const cleanupLoads: string[] = []
  const view = mountSetup({ cleanupList: async (kb: string) => { cleanupLoads.push(kb); return { tasks: [] } } }, { kb: 'kb', state: 'active', title: '合同' })
  try {
    await view.state.loadKnowledgeBases()
    await vue.nextTick()
    const initial = view.route.query
    view.route.query = { kb: 'kb', tab: 'cleanup' }
    await vue.nextTick()
    assert.equal(view.state.tab.value, 'cleanup')
    assert.equal(view.state.filter.value, '')
    assert.equal(view.state.titleQuery.value, '')
    assert.deepEqual(cleanupLoads, ['kb'])
    view.route.query = initial
    await vue.nextTick()
    assert.equal(view.state.tab.value, 'documents')
    assert.equal(view.state.filter.value, 'active')
    assert.equal(view.state.titleQuery.value, '合同')
  } finally { view.stop() }
})

test('cleanup uses the server filter, effective row status and scope-wide actionable count', async () => {
  const due = { document_id: 'due', status: 'pending_cleanup', effective_status: 'awaiting_confirmation', can_confirm: true }
  const requests: Array<[number, string]> = []
  const view = mountSetup({
    cleanupList: async (_kb: string, page: number, _pageSize: number, state: string) => {
      requests.push([page, state])
      return { tasks: [due], total: 1, actionable: 3 }
    },
  }, { kb: 'kb', tab: 'cleanup' })
  try {
    await view.state.loadKnowledgeBases()
    await vue.nextTick()
    view.state.cleanupFilter.value = 'awaiting_confirmation'
    requests.length = 0
    await view.state.loadCleanup(1)
    assert.deepEqual(requests, [[1, 'awaiting_confirmation']])
    assert.deepEqual(view.state.cleanupItems.value, [due])
    assert.equal(view.state.cleanupTotal.value, 1)
    assert.equal(view.state.cleanupActionCount.value, 3)
  } finally {
    view.stop()
  }
})

test('a failed cleanup refreshes the task so a retry uses the latest revision', async () => {
  let task = { knowledge_base_id: 'kb', document_id: 'doc', revision: 4, status: 'awaiting_confirmation', can_confirm: true }
  const revisions: number[] = []
  const view = mountSetup({
    cleanupList: async () => ({ tasks: [task] }),
    confirmCleanup: async (_kb: string, _id: string, revision: number) => {
      revisions.push(revision)
      if (revision === 4) {
        task = { ...task, revision: 5, status: 'failed' }
        throw { $httpStatus: 503 }
      }
    },
  })
  try {
    const state = view.state
    await state.loadKnowledgeBases()
    await vue.nextTick()
    await state.loadCleanup()
    await state.confirmCleanup(state.cleanupItems.value[0])
    assert.equal(state.cleanupItems.value[0]?.status, 'failed')
    await state.confirmCleanup(state.cleanupItems.value[0])
    assert.deepEqual(revisions, [4, 5])
  } finally { view.stop() }
})

test('cleanup ignores legacy early-cleanup flags in row and batch actions', async () => {
  const calls: Array<[string, string, number]> = []
  let tasks = [
    { knowledge_base_id: 'kb', document_id: 'due', revision: 1, status: 'awaiting_confirmation', can_confirm: true, can_cleanup_now: true },
    { knowledge_base_id: 'kb', document_id: 'early', revision: 2, status: 'pending_cleanup', can_confirm: false, can_cleanup_now: true },
    { knowledge_base_id: 'kb', document_id: 'blocked', revision: 3, status: 'pending_cleanup', can_confirm: false, can_cleanup_now: false },
  ]
  const view = mountSetup({
    cleanupList: async () => ({ tasks, total: tasks.length }),
    confirmCleanup: async (_kb: string, id: string, revision: number) => {
      calls.push(['confirm', id, revision])
      tasks = tasks.filter(task => task.document_id !== id)
    },
    confirmCleanupNow: async (_kb: string, id: string, revision: number) => {
      calls.push(['now', id, revision])
      tasks = tasks.filter(task => task.document_id !== id)
    },
  }, { kb: 'kb', tab: 'cleanup' })
  try {
    const state = view.state
    await state.loadKnowledgeBases()
    await vue.nextTick()
    await state.loadCleanup()
    assert.equal(state.cleanupSelectable(tasks[0]), true)
    assert.equal(state.cleanupSelectable(tasks[1]), false)
    assert.equal(state.cleanupSelectable(tasks[2]), false)
    state.toggleCleanupSelection(tasks[2])
    assert.equal(state.cleanupSelectionCount.value, 0)
    state.toggleCleanupPageSelection(true)
    assert.equal(state.cleanupSelectionCount.value, 1)
    assert.equal(state.cleanupPageAllSelected.value, true)
    state.clearCleanupSelection()
    state.toggleCleanupSelection(tasks[1])
    await state.confirmCleanup(tasks[1])
    await state.batchCleanup('cleanup')
    assert.deepEqual(calls, [])
    state.toggleCleanupPageSelection(true)
    await state.batchCleanup('cleanup')
    assert.deepEqual(calls, [['confirm', 'due', 1]])
  } finally { view.stop() }
})

test('the first document page renders immediately and a failed next page can be retried', async () => {
  const pages: number[] = []
  let fail = true
  const row = (document_id: string) => ({ document_id, annotations: {} })
  const fixture = mountSetup({ overview: async (_kb: string, page: number) => {
    pages.push(page)
    if (page === 2 && fail) { fail = false; throw new Error('fixture unavailable') }
    const documents = page === 1 ? Array.from({ length: 50 }, (_, index) => row(String(index))) : [row('last')]
    return { total: 51, page_size: 50, documents, rules: { rules: {} }, can_write: true }
  } })
  try {
    const { state } = fixture
    await state.loadKnowledgeBases()
    await vue.nextTick()
    assert.deepEqual(pages, [1])
    assert.equal(state.allDocuments.value.length, 50)
    await state.loadMoreDocuments()
    assert.equal(state.allDocuments.value.length, 50)
    assert.ok(state.documentPageError.value)
    await state.loadMoreDocuments()
    assert.deepEqual(pages, [1, 2, 2])
    assert.equal(state.allDocuments.value.at(-1)?.document_id, 'last')
    assert.equal(state.nextDocumentPage.value, 0)
  } finally { fixture.stop() }
})

test('the main list uses server order and loads only the expanded attachment page', async () => {
  const listOrders: string[] = []
  const childRequests: Array<[string, number]> = []
  const fixture = mountSetup({
    overview: async (_kb: string, page: number, _state: string, _title: string, _pageSize: number, sort: { by: string; order: string }) => {
      listOrders.push(`${sort.by}:${sort.order}`)
      return {
        list_mode: 'main', total: 2, attachment_total: 2, orphan_total: 1, page, page_size: 50,
        documents: [
          { document_id: 'parent', title: 'Z', attachment_count: 2, annotations: {} },
          { document_id: 'other', title: 'A', annotations: {} },
        ],
        rules: { rules: {} }, can_write: true,
      }
    },
    overviewAttachments: async (_kb: string, parent: string, page: number) => {
      childRequests.push([parent, page])
      return { documents: [{ document_id: `child-${page}`, search_match: true, annotations: {} }], total: 2, page, page_size: 1 }
    },
  })
  try {
    const { state } = fixture
    await state.loadKnowledgeBases()
    await vue.nextTick()
    await state.loadOverview()
    assert.equal(listOrders.at(-1), 'title:asc')
    assert.deepEqual(state.documentGroups.value.map((group: any) => group.parent?.document_id), ['parent', 'other', undefined])
    assert.equal(state.mainDocumentCount.value, 2)
    assert.equal(state.attachmentCount.value, 3)
    assert.equal(state.documentGroups.value[0].count, 2)
    assert.deepEqual(childRequests, [])
    state.toggleDocument('parent')
    await vue.nextTick()
    assert.deepEqual(childRequests, [['parent', 1]])
    assert.equal(state.documentGroups.value[0]?.children[0]?.document_id, 'child-1')
    await state.loadDocumentAttachments('parent')
    assert.deepEqual(childRequests, [['parent', 1], ['parent', 2]])
    assert.equal(state.documentGroups.value[0]?.children[1]?.document_id, 'child-2')
    state.sortDocuments('title')
    await vue.nextTick()
    assert.equal(listOrders.at(-1), 'title:desc')
  } finally { fixture.stop() }
})

test('cleanup reaches the 101st task and returns from an emptied last page', async () => {
  const pages: number[] = []
  let total = 101
  const doc = { knowledge_base_id: 'kb', document_id: 'last', revision: 1, can_confirm: true }
  const fixture = mountSetup({
    cleanupList: async (_kb: string, page: number) => {
      pages.push(page)
      return { total, tasks: page === 3 && total === 101 ? [doc] : [] }
    },
    confirmCleanup: async () => { total = 100 },
  })
  try {
    const { state } = fixture
    await state.loadKnowledgeBases()
    await vue.nextTick()
    await state.loadCleanup(3)
    assert.equal(state.cleanupItems.value[0]?.document_id, 'last')
    await state.confirmCleanup(doc)
    assert.deepEqual(pages, [3, 3, 2])
    assert.equal(state.cleanupPage.value, 2)
    assert.equal(state.cleanupTotal.value, 100)
  } finally { fixture.stop() }
})

test('refresh preserves the rules draft and blocks a stale save until reset', async () => {
  let revision = 1
  const writes: number[] = []
  const rules = () => ({ rules: { effective_delay_days: 0, valid_days: revision * 10, review_days: 0 }, token: String(revision) })
  const fixture = mountSetup({
    overview: async () => ({ total: 0, documents: [], rules: rules(), rule_revision: revision, can_write: true }),
    saveRules: async (_kb: string, expected: number) => { writes.push(expected); return { rules: rules(), rule_revision: revision } },
  })
  try {
    const { state } = fixture
    await state.loadKnowledgeBases()
    await vue.nextTick()
    state.ruleForm.valid_days = 45
    await state.loadOverview()
    assert.equal(state.ruleForm.valid_days, 45)
    assert.equal(state.ruleDirty.value, true)
    revision = 2
    await state.loadOverview()
    assert.equal(state.ruleForm.valid_days, 45)
    assert.equal(state.ruleOutdated.value, true)
    await state.submitRules()
    assert.deepEqual(writes, [])
    state.resetRuleForm()
    assert.equal(state.ruleForm.valid_days, 20)
    state.ruleForm.valid_days = 25
    await state.submitRules()
    assert.deepEqual(writes, [2])
  } finally { fixture.stop() }
})

test('date conflict reload uses a fresh revision and reapplies only the edited dates', async () => {
  const detailLoads: boolean[] = []
  const newUntil = '2027-05-01T09:00:00Z'
  const initial = { revision: 1, labels: {}, effective_until: '2027-04-01T09:00:00Z' }
  const current = { ...initial, revision: 2, effective_until: newUntil }
  const detail = (annotations: typeof initial) => ({ snapshot: { annotations }, can_write: true })
  const revisions: number[] = []
  const view = mountSetup({
    documentDetail: async (_kb: string, _id: string, fresh: boolean) => {
      detailLoads.push(fresh)
      return detail(fresh ? current : initial)
    },
    saveAnnotations: async (_kb: string, _id: string, revision: number, annotations: typeof initial & { review_due: string }) => {
      revisions.push(revision)
      if (revision === 1) throw { $httpStatus: 409 }
      assert.equal(annotations.effective_until, newUntil)
      assert.equal(model.toLocalInput(annotations.review_due), '2027-01-05T09:30')
      return detail({ ...annotations, revision: 3 })
    },
  })
  try {
    const state = view.state
    state.kb.value = 'kb'
    await vue.nextTick()
    await state.openDocument('doc', '合同')
    state.dateForm.review_due = '2027-01-05T09:30'
    await state.submitDocument()
    assert.equal(state.documentConflict.value, true)
    await state.reloadDocument()
    assert.deepEqual(detailLoads, [false, true])
    assert.equal(state.dateForm.effective_until, model.toLocalInput(newUntil))
    assert.equal(state.dateForm.review_due, '')
    assert.deepEqual(state.dateConflictDraft.value, { review_due: '2027-01-05T09:30' })
    await state.submitDocument()
    assert.deepEqual(revisions, [1])
    state.applyDateConflictDraft()
    await state.submitDocument()
    assert.deepEqual(revisions, [1, 2])
  } finally { view.stop() }
})
test('Lite removes both graph panels while the non-Lite tabs retain them', () => {
  for (const lite of [true, false]) {
    const app = mountSetup({}, { view: 'lineage' }, [], undefined, lite)
    try {
      assert.equal(app.state.workspaceView.value, lite ? '' : 'lineage')
      assert.equal(app.state.visibleWorkspaceTabs.some((item: { key: string }) => item.key === 'lineage'), !lite)
      assert.equal(app.state.visibleDetailGroups.some((group: { tabs: { key: string }[] }) => group.tabs.some(item => item.key === 'graph')), !lite)
    } finally { app.stop() }
  }
})

test('Lite document feedback opens existing correction records without a graph request', async () => {
  const graphReads: unknown[][] = []
  const app = mountSetup({ loadLineageGraph: async (...args: unknown[]) => { graphReads.push(args); return { nodes: [] } } }, {}, [], undefined, true)
  try {
    app.state.selectedKB.value = 'kb'
    app.state.selectedID.value = 'policy'
    await app.state.openCurrentVersionCorrections()
    assert.deepEqual(graphReads, [])
    assert.deepEqual(app.pushes, [{ name: 'documents', query: { view: 'feedback-materials', kb: 'kb', sourceDocument: 'policy' } }])
  } finally { app.stop() }
})

test('primary workspace views each have one navigation entry', () => {
  const source = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const views = ['families', 'associations', 'feedback-materials', 'lineage']
  const tabs = source.match(/const workspaceTabs=\[([\s\S]*?)\] as const/)?.[1] ?? ''
  assert.ok(tabs.length > 0, 'workspaceTabs must be declared')
  for (const view of views) {
    assert.ok(tabs.includes(`key:'${view}'`), `workspaceTabs must contain ${view}`)
  }
  const template = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.template?.content ?? ''
  assert.ok(
    template.includes('v-for="item in visibleWorkspaceTabs.filter'),
    'the top tab bar must render the workspace tabs',
  )
  assert.ok(
    template.includes('panel-correction-documents') && template.includes('panel-feedback-review'),
    'the unified workspace must expose corrections and review as distinct panels',
  )
})

test('governance replaces three primary entries and keeps old same-library links', async () => {
  const page = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor
  const listTabs = page.scriptSetup!.content.match(/const tabs=\[(.*?)\] as const/)?.[1] ?? ''
  assert.ok(!listTabs.includes("key:'cleanup'") && !listTabs.includes("key:'rules'"))
  const header = page.template!.content.split('</header>')[0]
  assert.match(header, /id="governance-settings-entry"[^>]+aria-controls="panel-governance"/)
  assert.doesNotMatch(header, /role="tab"|tabindex="-1"|cleanupActionCount/)
  assert.doesNotMatch(page.template!.content.slice(header.length), /id="governance-settings-entry"/)
  let cleanupReads = 0
  let writes = 0
  const app = mountSetup({
    cleanupList: async () => { cleanupReads++; return { tasks: [], total: 0 } },
    confirmCleanup: async () => { writes++ },
    holdCleanup: async () => { writes++ },
  }, { kb: 'kb', view: 'governance-health' }, undefined, undefined, true)
  try {
    await app.mount()
    await vue.nextTick()
    assert.equal(app.state.governanceSection.value, 'governance-health')
    assert.ok(!app.state.visibleWorkspaceTabs.some((item: { key: string }) => item.key === 'governance-health'))
    assert.equal(cleanupReads, 0)
    app.state.showGovernanceSection('rules')
    assert.deepEqual(app.pushes.at(-1), { name: 'documents', query: { kb: 'kb', tab: 'rules' } })
    app.route.query = { kb: 'kb', tab: 'rules' }
    await vue.nextTick()
    assert.equal(app.state.governanceSection.value, 'rules')
    assert.equal(cleanupReads, 0)
    app.route.query = { kb: 'kb', tab: 'cleanup' }
    await vue.nextTick()
    assert.equal(app.state.governanceSection.value, 'cleanup')
    assert.equal(cleanupReads, 1)
    assert.equal(app.state.cleanupSelectionCount.value, 0)
    assert.equal(writes, 0)
    app.route.query = { kb: 'kb', view: 'families', tab: 'cleanup' }
    await vue.nextTick()
    assert.equal(app.state.governanceSection.value, '')
    assert.equal(cleanupReads, 1)
    app.route.query = { kb: 'kb' }
    await vue.nextTick()
    assert.equal(app.state.governanceSection.value, '')
  } finally { app.stop() }
})

test('feedback and revisions retain their scoped bookmarks under one primary entry', async () => {
  const app = mountSetup({})
  try {
    assert.equal(app.state.visibleWorkspaceTabs.filter((t: {key:string}) => t.key === 'feedback-materials').length, 1)
    assert.ok(!app.state.visibleWorkspaceTabs.some((t: {key:string}) => t.key === 'revisions'))
    for (const [extra, section] of [
      [{view:'revisions', record:'revision-1'}, 'revisions'],
      [{view:'feedback-materials', sourceDocument:'policy', sourceVersion:'old'}, 'materials'],
      [{view:'feedback-materials', feedbackTab:'review', record:'feedback-1'}, 'review'],
      [{view:'feedback-governance', inbox:'1'}, 'review'],
    ] as const) {
      const query = {kb:'kb', ...extra} as Record<string,string>
      app.route.query = query
      await vue.nextTick()
      assert.equal(app.state.primaryWorkspace.value, 'feedback-materials')
      assert.equal(app.state.feedbackSection.value, section)
      app.state.openWorkspaceTab('feedback-materials')
      app.state.showFeedbackSection(section)
      assert.deepEqual(app.route.query, query)
      assert.deepEqual(app.pushes, [], 'choosing the active item must not lose the bookmark')
    }
    app.state.kb.value = 'kb'
    app.state.showFeedbackSection('revisions')
    assert.deepEqual(app.pushes.at(-1), {name:'documents', query:{kb:'kb', view:'revisions'}})
    app.state.showFeedbackSection('materials')
    assert.deepEqual(app.pushes.at(-1), {name:'documents', query:{kb:'kb', view:'feedback-materials'}})
    const count = app.pushes.length
    app.state.kb.value = ''
    app.state.showFeedbackSection('revisions')
    app.state.showFeedbackSection('materials')
    assert.equal(app.pushes.length, count, 'no scope means no navigation into a KB workflow')
  } finally { app.stop() }
})

test('the workbench no longer hosts a message centre; the native bell owns reminders', () => {
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  const source = parse(file).descriptor.scriptSetup!.content
  const tabs = source.match(/const workspaceTabs=\[([\s\S]*?)\] as const/)?.[1] ?? ''
  assert.ok(!tabs.includes("key:'messages'"), 'the message centre tab must be removed')
  assert.ok(!source.includes('loadMessages'), 'the merged inbox loader must be removed')
  assert.ok(!source.includes("view==='messages'"), 'the router must not accept a messages view')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(!template.includes('<MessageCenter'), 'the workbench must not render a second inbox')
})


test('the review panel shows the notification delivery state', () => {
  const template = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.template?.content ?? ''
  assert.ok(template.includes('reviewDeliveryLabel(alert.delivery_state, t)'), 'the panel must name the delivery state')
  assert.ok(template.includes('<t-tag'), 'the delivery badge must be a TDesign tag')
  assert.ok(template.includes(":theme=\"alert.delivery_state==='delivered'?'success':'default'\""), 'the delivery tag must be toned by delivery state')
  assert.ok(template.includes('alert.delivered_at'), 'the panel must show when the local callback accepted the reminder')
  assert.ok(!template.includes('待复核 →'), 'the fixed pill must not hide the real delivery state')
  assert.ok(template.includes("workbench.reviews.note"), 'the panel must not present a delivered reminder as human-read')
})
test('the workspace tab label set matches the router view contract', () => {
  const source = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const tabs = source.match(/const workspaceTabs=\[([\s\S]*?)\] as const/)?.[1] ?? ''
  for (const view of ['families', 'lineage', 'associations', 'feedback-materials']) {
    assert.ok(source.includes(`view==='${view}'`), `router must accept ${view}`)
    assert.ok(tabs.includes(`key:'${view}'`), `workspaceTabs must expose ${view}`)
  }
})

test('the feedback governance page exposes pending sample review', () => {
  const source = parse(readFileSync(new URL('../business/BusinessView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const template = parse(readFileSync(new URL('../business/BusinessView.vue', import.meta.url), 'utf8')).descriptor.template?.content ?? ''
  assert.ok(source.includes("feedback_sample_review"), 'the write action must be wired into the view')
  assert.ok(source.includes("sample_decision:sampleDecision.value"), 'the review decision must be sent in the payload')
  assert.ok(template.includes('sampleReviewPending(detail)'), 'only pending samples may show review controls')
  assert.ok(template.includes('<t-select v-model="sampleDecision"'), 'the review decision must be a TDesign select')
  assert.ok(source.includes('workbench.businessView.failQuarantineOption'), 'a failed review option must exist')
  assert.ok(template.includes("$t('workbench.businessView.sampleReviewNote')"), 'failed review must explain that it quarantines guidance')
})

test('permission-only views use the lightweight authority endpoint', () => {
  const business = parse(readFileSync(new URL('../business/BusinessView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  const families = parse(readFileSync(new URL('../families/FamilyWorkspaceView.vue', import.meta.url), 'utf8')).descriptor.scriptSetup!.content
  assert.ok(business.includes('await authority(scope)'), 'business view must not load a full overview just for can_write')
  assert.ok(!business.includes('overview(scope,1'), 'business view must not call overview for authority')
  assert.ok(families.includes('authority(scope)'), 'family workspace must use the lightweight authority read')
  assert.ok(!families.includes('overview(scope,1'), 'family workspace must not call overview for authority')
})

test('cross-KB creation from the target side is blocked with a clear hint', () => {
  const src = parse(readFileSync(new URL('../business/CreateForm.vue', import.meta.url), 'utf8'))
  const template = src.descriptor.template?.content ?? ''
  const script = src.descriptor.scriptSetup!.content
  assert.ok(script.includes("targetSideCrossBlocked"), 'a guard must exist for the target-side entry')
  assert.match(script, /if\([^\n]*targetSideCrossBlocked\.value[^\n]*\)return/, 'submit must refuse the blocked entry')
  assert.ok(template.includes('targetSideCrossBlocked ||'), 'the submit button must be disabled')
  assert.ok(script.includes("fixedDocument?.end==='target'&&!readingRelation(form.edge_type)"), 'only same-library reading relations are offered with a fixed target')
  assert.ok(template.includes("$t('workbench.formExtra.targetBlocked')"), 'the hint must name where to create other relations')
  assert.match(translate('workbench.formExtra.targetBlocked'), /从正文详情可新增同库补充说明和内容提示/)
})

test('review list supports ascending and descending review_due order', () => {
  const src = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8'))
  const template = src.descriptor.template?.content ?? ''
  const script = src.descriptor.scriptSetup!.content
  assert.ok(script.includes("reviewSort=ref<'asc'|'desc'>('asc')"), 'a sort direction must be tracked')
  assert.ok(script.includes('sortedReviewItems'), 'the list must be sorted before rendering')
  assert.ok(template.includes('v-for="alert in sortedReviewItems"'), 'the review list must render the sorted rows')
  assert.ok(template.includes('<t-radio-group v-model="reviewSort"'), 'the sort switch must be a TDesign radio group')
  assert.ok(template.includes('value="asc"') && template.includes('value="desc"'), 'both directions must be selectable')
})

test('document list uses WeKnora text colour and shows all documents in a scroll area', () => {
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  const script = parse(file).descriptor.scriptSetup!.content
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(file.includes('.document-link:hover,'), 'document names should only turn brand-coloured on hover')
  assert.ok(file.includes('background:transparent'), 'document names must not paint a hover plate')
  assert.ok(file.includes('.document-link :deep(.t-button__text) {'), 'the TDesign button text must wrap instead of being clipped')
  assert.ok(file.includes('white-space:normal;'), 'document names must wrap onto multiple lines')
  assert.ok(file.includes('color:var(--td-text-color-primary);'), 'document names default to WeKnora primary text colour')
  assert.ok(script.includes('loadMoreDocuments'), 'document pages load on demand')
  assert.ok(template.includes('v-for="group in documentGroups"'), 'table renders parent documents with their attachments')
  assert.ok(template.includes('<t-select id="lifecycle-state-filter"'), 'the state filter must be a TDesign select')
  assert.ok(template.includes('<t-input id="lifecycle-title-search"'), 'the title search must be a TDesign input')
  assert.ok(!template.includes('第 {{ page }} 页'), 'pagination footer must be removed')
  assert.ok(!template.includes('加载更多文档'), 'the list must not use a manual load-more button')
  assert.ok(file.includes('.document-list-scroll {'), 'the list must use the native scroll container')
  assert.ok(file.includes('overflow-y:auto;'), 'the list must scroll vertically inside the page')
  assert.match(file, /\.document-table thead tr,\s*\.document-table tbody tr\.document-row,\s*\.attachment-child \{[^}]*grid-template-columns:var\(--document-grid-columns\);/, 'the header, document rows, and attachment rows must share grid columns')
  assert.ok(file.includes('@container (max-width:720px)'), 'the list must collapse secondary columns like the native list')
})

test('document and cleanup lists use compact row density', () => {
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  assert.match(file, /\.document-table tbody tr\.document-row \{[^}]*min-height:44px;[^}]*padding-block:6px;/, 'document rows must use the compact native density')
  assert.match(file, /\.attachment-child \{[^}]*padding-block:6px;/, 'attachment rows must use the compact density')
  assert.match(file, /\.cleanup-table tbody tr\.cleanup-row \{[\s\S]*?min-height:44px;[\s\S]*?padding:6px 8px;/, 'cleanup rows must use the compact native density')
  assert.match(file, /\.cleanup-table \.cleanup-actions \{[\s\S]*?flex-wrap:nowrap;/, 'cleanup actions must stay on one line')
})

test('document list keeps attachment labels inline and fills the remaining viewport', () => {
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(template.includes('class="document-title-row"'), 'title and attachment label must share one flex row')
  assert.ok(template.includes("$t('workbench.lifecycle.attachmentTag')"), 'the list must show the localized attachment label')
  assert.ok(template.includes('mappingTagHint(group.parent.mapping_status)'), 'the attachment label must carry its full explanation')
  assert.ok(!template.includes('class="annex-original"'), 'the parent row must not repeat the original file name')
  assert.ok(template.includes("$t('workbench.list.originalFile'"), 'expanded attachment rows show the original file name')
  assert.ok(file.includes('.lifecycle-page--documents { display:flex; flex-direction:column; }'), 'the document tab must use a vertical flex layout')
  assert.ok(file.includes('.lifecycle-page--documents > #panel-documents .document-list-scroll { flex:1; min-height:0; }'), 'the document list must fill the remaining height')
})

test('documents group attachments under their parent and expand them on demand', async () => {
  const view = mountSetup({
    overview: async () => ({
      counts: {}, total: 2, page: 1, page_size: 50,
      documents: [
        { document_id: 'parent', title: '主件', state: 'active', annotations: { effective_from: '', effective_until: '2027-01-01', review_due: '', revision: 1 }, business_family: null, mapping_status: '' },
        { document_id: 'annex', title: '附件中文名', native_title: 'annex-01.docx', annex_original: 'annex-01.docx', parent_document_id: 'parent', attachment_sequence: 1, state: 'active', annotations: { effective_from: '', effective_until: '2027-01-01', review_due: '', revision: 1 }, business_family: null, mapping_status: 'candidate' },
      ],
      rules: { rules: { effective_delay_days: 0, valid_days: 0, review_days: 0 }, source: { tenant_id: 1, knowledge_base_id: 'kb' }, revision: 0 },
      rule_revision: 0, can_write: true,
    }),
  })
  try {
    view.state.kb.value = 'kb'
    await view.state.loadOverview()
    await vue.nextTick()
    assert.equal(view.state.documentGroups.value.length, 1)
    assert.equal(view.state.documentGroups.value[0]?.parent?.document_id, 'parent')
    assert.equal(view.state.documentGroups.value[0]?.children[0]?.document_id, 'annex')
    assert.equal(view.state.mainDocumentCount.value, 1)
    assert.equal(view.state.attachmentCount.value, 1)
    assert.equal(view.state.isDocumentExpanded('parent'), false)
    view.state.toggleDocument('parent')
    assert.equal(view.state.isDocumentExpanded('parent'), true)
    view.state.toggleDocument('parent')
    assert.equal(view.state.isDocumentExpanded('parent'), false)
    view.state.titleQuery.value = '附件中文名'
    await vue.nextTick()
    await vue.nextTick()
    assert.equal(view.state.isDocumentExpanded('parent'), true)
  } finally { view.stop() }
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(template.includes('class="tree-toggle"'), 'the parent row needs a chevron toggle')
  assert.ok(template.includes('class="attachment-expand-body"'), 'the attachment list must be an animated expand body')
  assert.ok(file.includes('.attachment-expand-body.is-collapsed { grid-template-rows:0fr; opacity:0; }'), 'collapsed attachments animate closed')
})

test('the feedback sub-tabs write the writable ref, not the readonly kind computed', () => {
  const file = readFileSync(new URL('../business/BusinessView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  assert.ok(template.includes("@click=\"feedbackTab='guidance'\""), 'the guidance tab must switch feedbackTab')
  assert.ok(template.includes("@click=\"feedbackTab='feedback'\""), 'the feedback tab must switch feedbackTab')
  assert.ok(!template.includes("@click=\"kind="), 'kind is a readonly computed and must not be assigned')
})

test('the workbench shows feedback review within its workspace', () => {
  const template = parse(readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')).descriptor.template!.content
  assert.doesNotMatch(template, />未归属反馈<\/t-button>/)
  assert.match(template, /id="tab-feedback-review"/)
})

test('workspace pages fill the viewport through the native list height chain', () => {
  const file = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  const template = parse(file).descriptor.template?.content ?? ''
  const shared = readFileSync(new URL('../business/business.css', import.meta.url), 'utf8')
  assert.ok(template.includes("'lifecycle-page--workspace':!!workspaceView"), 'workspace tabs must opt into the vertical shell')
  assert.ok(file.includes('.lifecycle-page--workspace {'), 'the workspace shell must be a flex column')
  assert.ok(file.includes('.lifecycle-page--workspace > #panel-workspace { flex:1; min-height:0; }'), 'the workspace panel must fill remaining height')
  assert.ok(shared.includes('#panel-workspace > .business-page'), 'embedded business pages must share the height chain')
  assert.ok(shared.includes('.workspace-list-scroll {'), 'the shared skeleton must expose a dedicated scroll region')
  assert.ok(shared.includes('position:sticky;'), 'the shared list header must be sticky')
})

test('workspace lists use one compact toolbar and no duplicated page furniture', () => {
  const read = (path: string) => parse(readFileSync(new URL(path, import.meta.url), 'utf8'))
  const business = read('../business/BusinessView.vue')
  const businessTpl = business.descriptor.template?.content ?? ''
  assert.ok(businessTpl.includes('v-if="!scope && !inboxOnly" class="page-heading"'), 'embedded business views must hide the duplicate page heading')
  assert.ok(businessTpl.includes('class="workspace-list-header"'), 'business records need one compact toolbar')
  assert.ok(businessTpl.includes('class="relation-query-dialog"'), 'relation query must open from the toolbar, not take a permanent row')
  assert.ok(businessTpl.includes('class="workspace-pager"'), 'business paging must be compact and inline')
  assert.ok(!businessTpl.includes('<footer class="pagination">'), 'business list must not keep a fixed footer')
  assert.ok(!businessTpl.includes('class="panel relation-query"'), 'relation query must not render as a panel card')

  const family = read('../families/FamilyWorkspaceView.vue')
  const familyTpl = family.descriptor.template?.content ?? ''
  assert.ok(familyTpl.includes('v-if="!scope" class="page-heading"'), 'embedded family view must hide the duplicate page heading')
  assert.ok(familyTpl.includes('class="family-summary"'), 'the family header must collapse into a compact summary strip')
  assert.ok(familyTpl.includes('class="workspace-list-header family-list-header"'), 'family lists need one compact toolbar')
  assert.ok(!familyTpl.includes('<footer class="pagination">'), 'family list must not keep a fixed footer')
  assert.ok(family.descriptor.scriptSetup?.content.includes('currentListCount'), 'family toolbar must count the current list')

  const correction = read('../feedback/CorrectionWorkspace.vue')
  const correctionTpl = correction.descriptor.template?.content ?? ''
  assert.ok(correctionTpl.includes('class="workspace-toolbar correction-toolbar"'), 'correction list needs one compact toolbar')
  assert.ok(correctionTpl.includes('class="correction-filters-advanced"'), 'advanced filters must stay collapsible')
  assert.ok(!correctionTpl.includes('class="correction-filters"'), 'the old permanent filter form must be gone')
  assert.ok(!correctionTpl.includes('class="more-corrections"'), 'load more must move into the toolbar')

  const shared = readFileSync(new URL('../business/business.css', import.meta.url), 'utf8')
  assert.ok(shared.includes('.workspace-toolbar {'), 'the shared skeleton must define the compact toolbar')
  assert.ok(shared.includes('.workspace-list-header .relation-filters {'), 'toolbar filters must lay out inline')
  assert.ok(shared.includes('.relation-query-results {'), 'relation results must scroll inside their own region')
})

test('workbench filters share one alignment and keep tag help behind a visible control', () => {
  const filters = readFileSync(new URL('./WorkbenchTagFilters.vue', import.meta.url), 'utf8')
  assert.ok(filters.includes('class="tag-filter-help"'), 'tag help needs a visible entry')
  assert.ok(filters.includes('tagFilterPending'), 'unapplied changes must be distinguishable')
  assert.ok(!filters.includes('class="tag-filter-hint"'), 'the long hint must not sit permanently in the toolbar')
  assert.ok(filters.includes('@media (max-width: 760px)'), 'tag selects must stack on narrow screens')
  const page = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  assert.ok(page.includes('class="scope-field"'), 'the library label and select must wrap as one group')
  assert.ok(page.includes('flex:0 1 240px'), 'the library select must shrink instead of overflowing')
})

test('desktop internal links stay inside the router instead of native anchors', () => {
  const files = [
    ['family history', new URL('../families/FamilyWorkspaceView.vue', import.meta.url)],
    ['binary revision', new URL('../business/BinaryRevisionPanel.vue', import.meta.url)],
    ['correction workspace', new URL('../feedback/CorrectionWorkspace.vue', import.meta.url)],
    ['chat references', new URL('../../components/ChatReferencesDrawer.vue', import.meta.url)],
  ] as const
  for (const [label, url] of files) {
    const file = readFileSync(url, 'utf8')
    assert.ok(!file.includes('<RouterLink'), label + ' must navigate through router.push, not RouterLink anchors')
  }
  const attachment = readFileSync(new URL('../lifecycle/AttachmentWorkbench.vue', import.meta.url), 'utf8')
  assert.ok(!/<t-link[^>]*:href=/.test(attachment), 'attachment title must not carry a native href')
  assert.ok(attachment.includes('@click="router.push(knowledgeRoute'), 'attachment title must navigate through the router')
  const chatStream = readFileSync(new URL('../chat/components/AgentStreamDisplay.vue', import.meta.url), 'utf8')
  assert.ok(chatStream.includes('void router.push(path)'), 'KB citations must use the router in desktop')
  assert.ok(chatStream.includes('await router.push(route)'), 'entity citations must use the router in desktop')
})

test('superseded parent keeps attachment content and only corrects the error text', () => {
  const lifecycle = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')
  assert.ok(lifecycle.includes(':parent-state="detail.snapshot.effective_state || detail.snapshot.current.state"'), 'the detail drawer must pass the effective parent state')
  const attachment = readFileSync(new URL('./AttachmentWorkbench.vue', import.meta.url), 'utf8')
  assert.ok(attachment.includes('parentState?: string'), 'the workbench must accept the parent state')
  const failBody = attachment.match(/function fail\(err: unknown\) \{([\s\S]*?)\n\}/)?.[1] ?? ''
  assert.ok(failBody.includes("props.parentState === 'superseded'"), 'error text must be corrected in fail(), not by hiding the workbench')
  assert.ok(failBody.includes('workbench.attachmentWorkbench.messages.parentSuperseded'), 'a superseded parent must explain that attachments are unavailable')
  const loadBody = attachment.match(/async function load\(\) \{([\s\S]*?)\n\}/)?.[1] ?? ''
  assert.ok(loadBody.includes('attachmentWorkbench(props.kb, props.documentId)'), 'attachment content must still load for a superseded parent')
  assert.ok(!loadBody.includes("props.parentState === 'superseded'"), 'load must not skip requests or clear content based on parent state')
})

test('drawer-embedded workspaces expand forms inline and teleport remaining dialogs to body', () => {
  const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8')
  const family = read('../families/FamilyWorkspaceView.vue')
  const familyTpl = parse(family).descriptor.template?.content ?? ''
  assert.ok(familyTpl.includes('class="family-action-panel"'), 'family actions must expand inline inside the workspace')
  assert.ok(familyTpl.includes('familyActionOpen && activeFamilyAction'), 'the inline panel must keep the existing open state')
  assert.ok(familyTpl.includes('workbench.familyUi.collapseAction'), 'the inline panel must be dismissible')
  assert.ok(!/header="(加入成员|登记下一次更替|新增关联)"/.test(familyTpl), 'family actions must not open modal dialogs inside the drawer')
  for (const [label, file] of [
    ['family', family],
    ['attachment', read('./AttachmentWorkbench.vue')],
    ['business', read('../business/BusinessView.vue')],
  ] as const) {
    const dialogs = (file.match(/<t-dialog/g) ?? []).length
    const attached = (file.match(/attach="body"/g) ?? []).length
    assert.ok(dialogs > 0, label + ' must expose dialog markup to verify')
    assert.equal(attached, dialogs, label + ' dialogs must teleport to body so the drawer transform cannot trap them')
  }
})

test('a workbench deep link opens the document inside the current knowledge base and clears the parameter', async () => {
  const opened: string[] = []
  const view = mountSetup({
    documentDetail: async (kb: string, id: string) => { opened.push(`${kb}:${id}`); throw new Error('detail unavailable') },
  }, { kb: 'kb', document: 'doc-1' })
  try {
    view.state.kb.value = 'kb'
    view.state.tab.value = 'documents'
    await vue.nextTick()
    assert.deepEqual(opened, ['kb:doc-1'], 'the linked document must load through the current knowledge base')
    assert.deepEqual(view.pushes[0], { name: 'documents', query: { kb: 'kb' } }, 'the consumed document parameter must be removed')
  } finally { view.stop() }
})

test('a cross-library workbench deep link switches the knowledge base before opening the document', async () => {
  const opened: string[] = []
  const view = mountSetup({
    documentDetail: async (kb: string, id: string) => { opened.push(`${kb}:${id}`); throw new Error('detail unavailable') },
  }, { kb: 'kb', document: 'doc-1' }, [{ id: 'kb', name: '测试库' }, { id: 'kb-b', name: '第二库' }])
  try {
    view.state.kb.value = 'kb'
    view.state.tab.value = 'documents'
    await vue.nextTick()
    assert.deepEqual(opened, ['kb:doc-1'])
    await view.state.loadKnowledgeBases()
    opened.length = 0
    view.pushes.length = 0
    view.route.query = { kb: 'kb-b', document: 'doc-b' }
    await vue.nextTick()
    await vue.nextTick()
    assert.equal(view.state.kb.value, 'kb-b', 'the link must switch to the knowledge base it names')
    assert.deepEqual(opened, ['kb-b:doc-b'], 'the linked document must open inside the linked knowledge base')
    assert.deepEqual(view.pushes[0], { name: 'documents', query: { kb: 'kb-b' } })
  } finally { view.stop() }
})

test('the drawer states verification, last sync and affected categories from the governance record', () => {
  const view = mountSetup({})
  try {
    assert.equal(view.state.governanceSync.value, undefined, 'no governance record must not invent a sync state')
    view.state.detail.value = { governance: { verified: false, missing_facts: ['lifecycle_current', 'family_fact'], last_synced_at: '2026-12-02T10:00:00Z' } }
    const synced = view.state.governanceSync.value
    assert.equal(synced.verified, false)
    assert.equal(synced.lastSynced, '2026-12-02T10:00:00Z')
    assert.deepEqual(synced.affected, [
      { key: 'lifecycle_current', label: translate('workbench.lifecycle.governanceFact.lifecycleCurrent') },
      { key: 'family_fact', label: 'family_fact' },
    ], 'unknown fact keys stay readable instead of being dropped')
    view.state.detail.value = { governance: { verified: true } }
    assert.deepEqual(view.state.governanceSync.value, { verified: true, lastSynced: '', affected: [], basis: '' })
  } finally { view.stop() }
})

test('the drawer names the unverified basis and opens the governance health view', () => {
  const view = mountSetup({})
  try {
    view.state.detail.value = { governance: { verified: false, degraded_reason: 'lifecycle_inconsistent,native_database_unavailable', missing_facts: [] } }
    assert.equal(view.state.governanceSync.value.basis, [
      translate('workbench.lifecycle.governanceBasisLifecycleInconsistent'),
      translate('workbench.lifecycle.governanceBasisNativeDatabaseUnavailable'),
    ].join(translate('workbench.lifecycle.degradedSeparator')), 'each reason is translated and joined like the overview message')
    view.state.detail.value = { governance: { verified: false, degraded_reason: 'custom_gap' } }
    assert.equal(view.state.governanceSync.value.basis, 'custom_gap', 'an unknown reason stays readable instead of being hidden')
    view.state.detail.value = { governance: { verified: true, degraded_reason: 'lifecycle_inconsistent' } }
    assert.equal(view.state.governanceSync.value.basis, '', 'a verified record reports no basis')
    view.state.kb.value = 'kb-1'
    view.state.showWorkspace('governance-health')
    assert.deepEqual(view.pushes.at(-1), { name: 'documents', query: { kb: 'kb-1', view: 'governance-health' } }, 'the strip opens governance health for the same knowledge base')
  } finally { view.stop() }
})

test('a workbench deep link does not hijack an open workspace view', async () => {
  const opened: string[] = []
  const view = mountSetup({
    documentDetail: async (kb: string, id: string) => { opened.push(`${kb}:${id}`); throw new Error('detail unavailable') },
  }, { kb: 'kb', document: 'doc-1', view: 'families' })
  try {
    view.state.kb.value = 'kb'
    view.state.tab.value = 'documents'
    view.state.openLinkedDocument()
    await vue.nextTick()
    assert.deepEqual(opened, [])
    assert.equal(view.pushes.length, 0)
  } finally { view.stop() }
})

test('opening a cleanup task reads its destination page, focuses only its exact row and does not select or write', async () => {
  const target = { knowledge_base_id: 'kb', document_id: 'exact', effective_status: 'failed', can_confirm: true }
  const tasks = Array.from({ length: 20 }, (_, i) => i === 12 ? target : { ...target, document_id: 'other-' + i })
  const requests: unknown[][] = [], mutations: unknown[] = []
  const app = mountSetup({
    cleanupList: async (...args: unknown[]) => {
      requests.push(args)
      return { total: 100, tasks: args[2] === 20 ? tasks : [tasks[1], target] }
    },
    confirmCleanup: (...args: unknown[]) => mutations.push(args),
    holdCleanup: (...args: unknown[]) => mutations.push(args),
  }, { kb: 'kb', tab: 'reviews' })
  try {
    await app.state.loadKnowledgeBases(); await vue.nextTick()
    await app.state.loadTaskCleanup(3)
    app.state.cleanupFilter.value = 'failed'
    await app.state.openTaskRecord('cleanup', app.state.taskQueues.value[0].items[12])
    app.route.query = (app.pushes.at(-1) as {query: Record<string,string>}).query
    await vue.nextTick(); await new Promise(resolve => setTimeout(resolve, 0))
    assert.deepEqual(requests.filter(row => row[2] === 50), [['kb', 2, 50, '']])
    assert.equal(app.state.cleanupFocusId.value, 'exact')
    const focused: string[] = []
    for (const row of app.state.cleanupItems.value) {
      app.state.vFocusCleanupRecord({ focus: () => focused.push(row.document_id) }, { value: app.state.isCleanupTarget(row), oldValue: null })
    }
    assert.deepEqual(focused, ['exact'])
    assert.equal(app.state.cleanupSelectionCount.value, 0)
    assert.deepEqual(mutations, [])
  } finally { app.stop() }
})

test('a stale, missing or wrong-library cleanup task never focuses a replacement row', async () => {
  for (const scenario of ['missing', 'wrong row library', 'leave before resolution', 'invalid card']) {
    const task = { knowledge_base_id: 'kb', document_id: 'doc', effective_status: 'failed' }
    let resolve!: (value: unknown) => void
    const app = mountSetup({
      cleanupList: async (_scope: string, _page: number, size: number) => size === 20 ? { tasks: [task], total: 1 } : new Promise(done => { resolve = done }),
    }, { kb: 'kb', tab: 'reviews' }, [{ id: 'kb', name: 'A' }, { id: 'other', name: 'B' }])
    try {
      await app.state.loadKnowledgeBases(); await app.state.loadTaskCleanup(1)
      const card = app.state.taskQueues.value[0].items[0]
      await app.state.openTaskRecord('cleanup', scenario === 'invalid card' ? { ...card, recordId: '' } : card)
      if (scenario === 'invalid card') { assert.equal(app.pushes.length, 0); continue }
      app.route.query = (app.pushes.at(-1) as {query: Record<string,string>}).query
      await vue.nextTick()
      if (scenario === 'leave before resolution') {
        app.route.query = {kb:'other', tab:'documents'}; await vue.nextTick()
      }
      resolve({ tasks: scenario === 'missing' ? [] : [{ ...task, knowledge_base_id: scenario === 'wrong row library' ? 'other' : 'kb' }], total: 1 })
      await new Promise(done => setTimeout(done, 0))
      assert.equal(app.state.cleanupFocusId.value, '')
      assert.equal(Boolean(app.state.cleanupLocateMiss.value), scenario !== 'leave before resolution')
      assert.equal(app.state.cleanupSelectionCount.value, 0)
    } finally { app.stop() }
  }
})

test('governance header uses scoped current anomalies, not actionable counts or historical failures', async () => {
  const app = mountSetup({})
  try {
    await app.mount()
    await vue.nextTick()
    const state = app.state
    const overview = state.data.value
    const setQueue = (blocked: number, dead: number) => ({
      knowledge_base_id: 'kb', tags: { ready: true, missing: [] },
      outbox: { pending: 4, processing: 2, blocked, dead }, tag_failures: { total: 9 },
    })
    state.data.value = { ...overview, cleanup: { actionable: 8, pending: 5, awaiting: 3, failed: 0 } }
    assert.equal(state.governanceHeaderIssue.value, false)
    state.acceptHealthSnapshot('kb', setQueue(0, 0))
    assert.equal(state.governanceHeaderIssue.value, false)
    state.acceptHealthSnapshot('kb', setQueue(1, 0))
    assert.equal(state.governanceHeaderIssue.value, true)
    state.acceptHealthSnapshot('kb', undefined) // data unavailable is not a confirmed anomaly
    assert.equal(state.governanceHeaderIssue.value, false)
    state.acceptHealthSnapshot('kb', { ...setQueue(1, 1), knowledge_base_id: 'other' })
    state.acceptHealthSnapshot('other', { ...setQueue(1, 1), knowledge_base_id: 'other' })
    assert.equal(state.governanceHeaderIssue.value, false)
    state.acceptHealthSnapshot('kb', setQueue(0, 2))
    assert.equal(state.governanceHeaderIssue.value, true)
    state.acceptHealthSnapshot('kb', undefined)
    state.data.value.cleanup.failed = 1
    assert.equal(state.governanceHeaderIssue.value, true)
    state.error.value = 'forbidden'
    assert.equal(state.governanceHeaderIssue.value, false)
    state.error.value = ''
    state.data.value = { ...overview, degraded: true, degraded_reason: 'lifecycle_inconsistent' }
    assert.equal(state.governanceHeaderIssue.value, true)
    state.data.value.degraded_reason = 'native_database_unavailable'
    assert.equal(state.governanceHeaderIssue.value, false)
  } finally { app.stop() }
})

test('diagnostics remain available on a Host error, not after this library rejects access', async () => {
  let status=503
  const app=mountSetup({overview:async()=>{throw {$httpStatus:status}}},{kb:'kb',view:'governance-health'})
  try {
    await app.mount()
    await vue.nextTick()
    assert.equal(app.state.canReadGovernanceHealth.value,true)
    assert.equal(app.state.governanceHeaderIssue.value,false)
    for (status of [401,403,404]) {
      await app.state.loadOverview()
      assert.equal(app.state.canReadGovernanceHealth.value,false)
      assert.equal(app.state.governanceHeaderIssue.value,false)
    }
  } finally { app.stop() }
})

test('attachment notice opens and scrolls only the matching library attachment queue', async () => {
  const view = mountSetup({}, { kb: 'kb', tab: 'reviews' })
  const scrolls: unknown[] = []
  try {
    await view.state.loadKnowledgeBases()
    view.state.attachmentTaskSection.value = { scrollIntoView: (options: unknown) => scrolls.push(options) }
    view.state.toggleTaskSection('attachments')
    view.route.query = { kb: 'missing', tab: 'reviews', task: 'attachments' }
    await vue.nextTick()
    assert.equal(view.state.isTaskSectionCollapsed('attachments'), true)
    assert.deepEqual(scrolls, [])
    view.route.query = { kb: 'kb', tab: 'reviews', task: 'attachments' }
    await vue.nextTick()
    assert.equal(view.state.isTaskSectionCollapsed('attachments'), false)
    assert.deepEqual(scrolls, [{ block: 'nearest' }])
    assert.equal(view.state.selectedID.value, '')
  } finally { view.stop() }
})

test('association deep-link fields never carry to another knowledge base', () => {
  const query = { kb: 'a', view: 'associations', relationDocument: 'doc-a', relationEndpoint: 'doc-a',
    relationType: 'conflicts_with', relationStatus: 'confirmed', relationKB: 'a', relationPage: '3', record: 'relation-a' }
  const app = mountSetup({}, query, [{ id: 'a', name: 'A' }, { id: 'b', name: 'B' }])
  try {
    app.state.kb.value = 'a'
    app.state.syncScopeQuery()
    assert.deepEqual(app.pushes.at(-1), { name: 'documents', query })
    app.state.kb.value = 'b'
    app.state.syncScopeQuery()
    assert.deepEqual(app.pushes.at(-1), { name: 'documents', query: { kb: 'b', view: 'associations' } })
  } finally { app.stop() }
})
