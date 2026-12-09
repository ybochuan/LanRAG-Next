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

test('responsive cleanup grid overrides follow the base grid declarations', () => {
  const base = source.slice(source.indexOf('.cleanup-table thead tr {'), source.lastIndexOf('</style>'))
  const lastNarrow = source.lastIndexOf('@container (max-width:720px)')
  assert.ok(lastNarrow > source.lastIndexOf('.cleanup-table .cleanup-actions .t-button'), 'narrow grid override must follow base cleanup css')
  const tail = source.slice(lastNarrow)
  assert.match(tail, /\.cleanup-table thead tr,\s*\.cleanup-table tbody tr\.cleanup-row \{ grid-template-columns:40px minmax\(0,1fr\) 200px; \}/)
  assert.ok(base.length > 0)
})

test('responsive display overrides follow the equally specific hidden defaults', () => {
  const hidden = source.match(/^\.cleanup-compact-meta \{\s*display:none;/m)
  const shown = source.match(/^\s+\.cleanup-compact-meta \{ display:flex; \}/m)
  assert.ok(hidden && shown)
  assert.ok(hidden.index! < shown.index!, 'wide-screen default must precede the responsive override')
})
