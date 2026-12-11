import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'
import { parse } from '@vue/compiler-sfc'
import * as vue from 'vue'
import ts from 'typescript'

const { descriptor } = parse(readFileSync(new URL('./AttachmentWorkbench.vue', import.meta.url), 'utf8'))
const code = ts.transpileModule(descriptor.scriptSetup!.content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
const tick = () => new Promise<void>(resolve => setImmediate(resolve))
function mount(api: Record<string, unknown> = {}) {
  const props = vue.reactive({ kb: 'test', documentId: 'parent', canWrite: true })
  const scope = vue.effectScope()
  const modules: Record<string, unknown> = {
    vue: { ...vue, onBeforeUnmount() {} }, 'vue-router': { useRouter: () => ({}) },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    '@/api/attachmentWorkbench': { attachmentWorkbench: async () => ({ parent_id: 'parent', items: [] }), ...api },
    '@/api/knowledge-base': api, '@/api/business': api, '@/api/relatedAttachments': {}, '@/router/documentLocations': {},
    '@/utils/confirm': { confirmAction: async () => true, ...api }, '@/stores/auth': { useAuthStore: () => ({ effectiveTenantId: 'tenant' }) },
    '../business/model': { httpStatus: () => 409 },
  }
  const state = scope.run(() => new Function('exports','require','defineProps','defineEmits','defineExpose',code +
    ';return { error, message, upload, selectUpload, uploadFile, showUpload, showPicker, searchFiles, picked, movePicked, executeAction, pendingAction, selected, showPreview, importSelected, archiveIDs, showArchive, archive, showEdit, editTitle, editing, referenceID, save, linkPicked, attachmentParseLabel, canRetryParse, retryParse, load }'
  )({}, (key: string) => modules[key], () => props, () => () => {}, () => {}))
  return { state, props, stop: () => scope.stop() }
}

test('all six body-attached actions render feedback inside their own dialog', () => {
  const dialogs = descriptor.template!.content.match(/<t-dialog\b[\s\S]*?<\/t-dialog>/g)!
  assert.equal(dialogs.length, 6)
  for (const dialog of dialogs) {
    assert.match(dialog, /attach="body"/)
    assert.match(dialog, /<t-alert[^>]*\b(error|dialogFeedback)\b/)
  }
})

test('oversize upload never submits, retry keeps its file, closing clears feedback', async t => {
  let calls = 0
  const { state: s, stop } = mount({ uploadWorkbenchAttachment: async () => { if (++calls === 1) throw Error('failure') } })
  t.after(stop); await tick()
  s.showUpload.value = true
  s.selectUpload([{ raw: { size: 20 * 1024 * 1024 } }])
  await s.upload(); assert.equal(calls, 0); assert.match(s.message.value, /uploadTooBig$/)
  s.showUpload.value = false; await tick(); assert.equal(s.message.value, '')
  s.showUpload.value = true
  s.selectUpload([{ raw: { size: 5 } }])
  await s.upload(); assert.equal(calls, 1); assert.match(s.error.value, /conflict$/)
  assert.equal(s.uploadFile.value.size, 5); assert.equal(s.showUpload.value, true)
  await s.upload(); assert.equal(calls, 2); assert.equal(s.showUpload.value, false)
  assert.match(s.message.value, /uploadDone$/)
})

test('late failed picker search cannot surface in a new dialog', async t => {
  let reject!: (e: Error) => void
  const { state: s, stop } = mount({ listKnowledgeFiles: () => new Promise((_, r) => { reject = r }) })
  t.after(stop); await tick()
  s.showPicker.value = true
  const request = s.searchFiles()
  s.showPicker.value = false; s.showUpload.value = true
  reject(Error('stale')); await request
  assert.equal(s.error.value, '')
})

test('failed deletion preserves original confirmation; cancelling clears the error', async t => {
  const { state: s, stop } = mount({ delKnowledgeDetails: async () => { throw Error('failed') } })
  t.after(stop); await tick()
  s.pendingAction.value = { action: 'delete', item: { id: 'a' } }
  await s.executeAction()
  assert.match(s.error.value, /conflict$/); assert.equal(s.pendingAction.value.item.id, 'a')
  s.pendingAction.value = null; await tick(); assert.equal(s.error.value, '')
})

test('write failures keep extraction, relation, archive, edit and detach inputs available', async t => {
  const bad = async () => { throw Error('failed') }
  const item = { id: 'a', managed: true, state: 'current', relation_id: 'r' }
  const { state: s, stop } = mount({ updateAttachment: bad, write: bad, moveKnowledgeToFolder: bad,
    attachmentWorkbench: async () => ({ parent_id: 'parent', items: [item] }) })
  t.after(stop); await tick()
  for (const [dialog, action, field, value] of [
    ['showPreview', 'importSelected', 'selected', ['fingerprint']],
    ['showPicker', 'linkPicked', 'picked', 'other-document'],
    ['showArchive', 'archive', 'archiveIDs', ['a']],
    ['showEdit', 'save', 'editTitle', 'new title'],
  ] as const) {
    s[dialog].value = true; s[field].value = value
    if (dialog === 'showEdit') { s.editing.value = item; s.referenceID.value = 'ref' }
    await s[action]()
    assert.match(s.error.value, /conflict$/)
    assert.equal(s[dialog].value, true); assert.deepEqual(s[field].value, value)
    s[dialog].value = false; assert.equal(s.error.value, '')
  }
  s.pendingAction.value = { action: 'detach', item }
  await s.executeAction(); assert.match(s.error.value, /conflict$/)
  assert.equal(s.pendingAction.value.item.relation_id, 'r')
})

test('refresh failure after a successful upload does not reopen a submitted form', async t => {
  let reads = 0, writes = 0
  const { state: s, stop } = mount({ attachmentWorkbench: async () => {
    if (++reads > 1) throw Error('offline')
    return { parent_id: 'parent', items: [] }
  }, uploadWorkbenchAttachment: async () => { writes++ } })
  t.after(stop); await tick()
  s.showUpload.value = true; s.selectUpload([{ raw: { size: 50 } }])
  await s.upload()
  assert.equal(s.showUpload.value, false); assert.equal(s.uploadFile.value, undefined)
  assert.match(s.error.value, /conflict$/); assert.equal(writes, 1)
})

test('scope change during a link never archives the selected file in another library', async t => {
  let complete!: () => void, moves = 0
  const { state: s, props, stop } = mount({
    write: () => new Promise<void>(resolve => { complete = resolve }),
    moveKnowledgeToFolder: async () => { moves++ },
  })
  t.after(stop); await tick()
  s.showPicker.value = true; s.movePicked.value = true; s.picked.value = 'file'
  const pending = s.linkPicked()
  props.kb = 'next'; await tick(); complete(); await pending
  assert.equal(moves, 0); assert.equal(s.message.value, ''); assert.equal(s.error.value, '')
})

const failedAttachment = {
  id: 'existing-id', file_hash: 'same-content', managed: true, relation_type: 'attachment_of',
  state: 'current', parse_status: 'failed', title: '附件一',
}
const nativeFailed = { success: true, data: { id: failedAttachment.id, knowledge_base_id: 'test', parse_status: 'failed' } }

test('saved managed file and native parsing are independent, including completed and unknown', async t => {
  const { state: s, stop } = mount()
  t.after(stop); await tick()
  assert.match(descriptor.template!.content, /attachmentWorkbench\.parse\.saved/)
  for (const [status, label] of [
    ['pending', 'parse.pending'], ['processing', 'parse.processing'], ['finalizing', 'parseStatusFinalizing'],
    ['completed', 'parse.completed'], ['failed', 'parse.failed'], ['unexpected', 'parse.unknown'], ['', 'parse.unknown'],
  ]) assert.ok(s.attachmentParseLabel({ ...failedAttachment, parse_status: status }).endsWith(label), status)
  assert.equal(s.attachmentParseLabel({ ...failedAttachment, state: 'historical' }), '')
  assert.equal(s.canRetryParse({ ...failedAttachment, managed: false }), false)
  assert.equal(s.canRetryParse({ ...failedAttachment, relation_type: 'template_for' }), false)
})

test('confirmed retry posts once to the existing attachment with no overrides and cannot double submit before refresh', async t => {
  const posts: unknown[][] = []
  const { state: s, stop } = mount({
    attachmentWorkbench: async () => ({ parent_id: 'parent', parent_version: 'p1', items: [failedAttachment] }),
    getKnowledgeDetails: async () => nativeFailed,
    reparseKnowledge: async (...args: unknown[]) => { posts.push(args); return nativeFailed },
  })
  t.after(stop); await tick()
  await Promise.all([s.retryParse(failedAttachment), s.retryParse(failedAttachment)])
  await s.retryParse(failedAttachment)
  assert.deepEqual(posts, [[failedAttachment.id]])
  assert.equal(s.canRetryParse(failedAttachment), false)
})

test('retry declines cancellation, stale native status, wrong library and switching away mid-check', async t => {
  let confirm = false, reads = 0, posts = 0
  let reply = nativeFailed
  let resolveRead: ((value: typeof nativeFailed) => void) | undefined
  const { state: s, props, stop } = mount({
    attachmentWorkbench: async () => ({ parent_id: 'parent', parent_version: 'p1', items: [failedAttachment] }),
    confirmAction: async () => confirm,
    getKnowledgeDetails: async () => { reads++; return reads < 3 ? reply : new Promise(r => { resolveRead = r }) },
    reparseKnowledge: async () => { posts++; return nativeFailed },
  })
  t.after(stop); await tick()
  await s.retryParse(failedAttachment)
  assert.equal(reads, 0)
  confirm = true
  reply = { ...nativeFailed, data: { ...nativeFailed.data, parse_status: 'processing' } }
  await s.retryParse(failedAttachment)
  reply = { ...nativeFailed, data: { ...nativeFailed.data, knowledge_base_id: 'other' } }
  await s.retryParse(failedAttachment)
  const request = s.retryParse(failedAttachment)
  await tick()
  props.documentId = 'other-parent'
  resolveRead!(nativeFailed)
  await request
  assert.equal(posts, 0)
})

test('uncertain retry does not resubmit until a successful explicit refresh', async t => {
  let reads = 0, posts = 0
  const { state: s, stop } = mount({
    attachmentWorkbench: async () => {
      if (++reads === 3) throw Error('refresh failed')
      return { parent_id: 'parent', parent_version: 'p1', items: [failedAttachment] }
    },
    getKnowledgeDetails: async () => nativeFailed,
    reparseKnowledge: async () => { posts++; throw Error('timeout') },
  })
  t.after(stop); await tick()
  await s.retryParse(failedAttachment)
  assert.match(s.message.value, /nativeReparseVerify$/)
  await s.load()
  await s.retryParse(failedAttachment)
  assert.equal(posts, 1)
  await s.load()
  await s.retryParse(failedAttachment)
  assert.equal(posts, 2)
})

test('retry does not act on replaced content or a changed parent version', async t => {
  let reads = 0, nativeReads = 0, posts = 0
  let parentVersion = 'p2'
  const { state: s, stop } = mount({
    attachmentWorkbench: async () => ({
      parent_id: 'parent', parent_version: ++reads === 1 ? 'p1' : parentVersion,
      items: [reads < 3 ? failedAttachment : { ...failedAttachment, file_hash: 'new-content' }],
    }),
    getKnowledgeDetails: async () => { nativeReads++; return nativeFailed },
    reparseKnowledge: async () => { posts++; return nativeFailed },
  })
  t.after(stop); await tick()
  await s.retryParse(failedAttachment)
  parentVersion = 'p1'
  await s.retryParse(failedAttachment)
  assert.equal(nativeReads, 0)
  assert.equal(posts, 0)
})
