import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')

test('compact cleanup rows include the localized reason only for a failed record', () => {
  assert.match(source, /class="cleanup-compact-meta"[^]*?<small v-if="task\.effective_status==='failed'" class="cleanup-reason cleanup-compact-reason">\{\{ cleanupFailureReason\(task\) \}\}<\/small>[^]*?<\/td>/)
})

test('compact cleanup reason becomes visible when the wide status column is hidden', () => {
  const narrow = source.slice(source.indexOf('@container (max-width:560px)'), source.indexOf('.lifecycle-page {', source.indexOf('@container (max-width:560px)')))
  assert.match(narrow, /\.cleanup-status \{ display:none; \}/)
  assert.match(narrow, /\.cleanup-compact-meta \.cleanup-compact-reason \{ display:block;/)
  assert.match(source, /\.cleanup-compact-reason \{ display:none; \}/)
})
