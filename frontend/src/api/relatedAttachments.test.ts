import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import type * as attachmentApi from './relatedAttachments'

const compiled = ts.transpileModule(readFileSync(new URL('./relatedAttachments.ts', import.meta.url), 'utf8'),
  { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
const item = { knowledge_id: 'child', knowledge_base_id: 'kb', parent_document_id: 'parent',
  file_name: 'original.pdf', download_url: '/api/v1/knowledge/child/download' }

function fixture(fetch: () => Promise<Blob>, save: () => Promise<unknown>) {
  const events: string[] = []
  const exports: Partial<typeof attachmentApi> = {}
  const dependencies: Record<string, unknown> = {
    '@/api/knowledge-base': { downKnowledgeDetails: (id: string) => { events.push(id); return fetch() } },
    '@/utils/request': { downloadResponseName: () => 'server.pdf' },
    '@/utils/desktopDownload': { saveBusinessDownload: (_blob: Blob, meta: { fileName: string }) => { events.push(meta.fileName); return save() } },
  }
  runInNewContext(compiled, { Blob, exports, require: (name: string) => dependencies[name] })
  return { events, ...exports as typeof attachmentApi }
}

test('an inaccessible source or failed fetch never opens the save dialog', async () => {
  for (const [status, key] of [[404, 'chat.attachmentUnavailable'], [503, 'chat.attachmentFetchFailed']] as const) {
    const f = fixture(async () => { throw { $httpStatus: status } }, async () => assert.fail('opened save dialog'))
    await assert.rejects(f.downloadRelatedAttachment(item), error => f.attachmentDownloadErrorKey(error) === key)
    assert.deepEqual(f.events, ['child'])
  }
  const f = fixture(async () => new Blob(['{}'], { type: 'application/json' }), async () => assert.fail('opened save dialog'))
  await assert.rejects(f.downloadRelatedAttachment(item), error => f.attachmentDownloadErrorKey(error) === 'chat.attachmentFetchFailed')
})

test('local save failures are distinct from source failures; cancellation is not an error', async () => {
  for (const canceled of [false, true]) {
    const f = fixture(async () => new Blob(['data']), async () => {
      if (canceled) return { mode: 'canceled' }
      throw new Error('disk error')
    })
    if (canceled) assert.equal((await f.downloadRelatedAttachment(item)).mode, 'canceled')
    else await assert.rejects(f.downloadRelatedAttachment(item), error => f.attachmentDownloadErrorKey(error) === 'chat.attachmentSaveFailed')
    assert.deepEqual(f.events, ['child', 'server.pdf'])
  }
})
