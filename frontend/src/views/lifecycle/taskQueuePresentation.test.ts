import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')

test('an empty page after the first can still navigate back', () => {
  assert.match(source, /<p v-else class="empty">[^\n]*workbench\.tasks\.empty[^\n]*<\/p>\s*<div v-if="!queue\.error && !queue\.loading && \(queue\.items\.length \|\| queue\.page>1\)" class="task-pager">/)
  assert.match(source, /:disabled="!queue\.hasMore" @click="moveTaskQueue\(queue\.key,1\)"/)
})

test('actionable feedback and revision rows name their destination', () => {
  assert.match(source, /queue\.key==='feedback' \? 'workbench\.tasks\.openFeedback' : queue\.key==='revisions' \? 'workbench\.tasks\.openRevision'/)
})

test('only known queue reasons are mapped to existing locale keys', async () => {
  const { taskQueueReasonKey } = await import('./taskQueueReasons')
  assert.equal(taskQueueReasonKey('confirm_activation'), 'workbench.tasks.reasonConfirmActivation')
  assert.equal(taskQueueReasonKey('split_members'), 'workbench.tasks.reasonSplitMembers')
  assert.equal(taskQueueReasonKey('constructor'), undefined)
  assert.equal(taskQueueReasonKey('server-raw'), undefined)
  assert.match(source, /item\.reasonKey[^\n]*\$t\(item\.reasonKey\)/)
})
