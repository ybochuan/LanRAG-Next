import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./LifecycleView.vue', import.meta.url), 'utf8')

test('document header, main rows and attachment rows use the same grid and box model', () => {
  assert.match(source, /\.document-table thead tr,\s*\.document-table tbody tr\.document-row,\s*\.attachment-child\s*\{[^}]*box-sizing:border-box;[^}]*width:100%;[^}]*grid-template-columns:var\(--document-grid-columns\);[^}]*padding-inline:var\(--document-grid-inset\)/)
  assert.match(source, /\.document-table tbody tr\.attachment-expand-row\s*\{[^}]*padding:0;/)
  assert.match(source, /\.attachment-child-title\s*\{[^}]*padding-inline-start:var\(--document-title-inset\)/)
  assert.match(source, /\.document-table th:first-child\s*\{[^}]*padding-inline-start:var\(--document-title-inset\)/)
})

test('narrow documents update the shared track definition instead of overriding rows', () => {
  assert.match(source, /@container \(max-width:720px\)\s*\{\s*\.document-table\s*\{\s*--document-responsive-columns:minmax\(0,1fr\) minmax\(0,136px\);/)
  assert.match(source, /@container \(max-width:560px\)\s*\{\s*\.document-table\s*\{\s*--document-responsive-columns:minmax\(0,1fr\);/)
  assert.match(source, /\.document-compact-meta \.compact-state \{ display:inline-flex; \}/)
})

test('all lifecycle badges can wrap without forcing the adjacent cell wider', () => {
  const table = source.slice(source.indexOf('<table class="document-table">'), source.indexOf('</table>', source.indexOf('<table class="document-table">')))
  assert.equal((table.match(/document-state-tag/g) ?? []).length, 4)
  assert.match(source, /\.document-state-tag\s*\{[^}]*max-width:100%;[^}]*height:auto;[^}]*white-space:normal;[^}]*overflow-wrap:anywhere;/)
})
