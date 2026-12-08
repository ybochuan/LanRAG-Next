import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./PanelResizeHandle.vue', import.meta.url), 'utf8')

test('the resize handle keeps keyboard resizing and restores the cursor', () => {
  assert.match(source, /@keydown="onKeydown"/)
  assert.match(source, /'ArrowLeft', 'ArrowRight'/)
  assert.match(source, /document\.body\.style\.cursor = previous\.cursor/)
  assert.match(source, /@blur="finish\(\)"/)
})

test('reduced motion drops the grip slide but keeps the hover and focus affordance', () => {
  assert.match(source, /@media \(prefers-reduced-motion: reduce\)/)
  assert.match(source, /transition: none;/)
  assert.match(source, /&:focus-visible \{/)
  assert.match(source, /outline: 2px solid var\(--td-brand-color\)/)
})