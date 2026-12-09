import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./ReaderAttachments.vue', import.meta.url), 'utf8')

test('attachment loading describes attachments, not the relation query', () => {
  assert.match(source, /v-else-if="loading"[^\n]*reader\.loadingAttachments/)
  assert.doesNotMatch(source, /reader\.loadingRelations/)
})

test('each attachment action announces both the action and the target', () => {
  for (const action of ['openAttachment', 'compareAttachment']) {
    assert.match(source, new RegExp(`:aria-label="\\$t\\('reader\\.${action}', \\{ title: item\\.title \\|\\| item\\.file_name \\|\\| item\\.id \\}\\)"`))
  }
})
