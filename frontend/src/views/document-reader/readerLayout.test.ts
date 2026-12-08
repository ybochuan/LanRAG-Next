import assert from 'node:assert/strict'
import test from 'node:test'
import { readerNarrow } from './readerLayout'

const content = (viewport: number) => viewport - 64

test('two panes stay side by side only while each keeps a readable width', () => {
  assert.equal(readerNarrow(content(1366), false, false), false)
  assert.equal(readerNarrow(content(1366), true, false), true)
  assert.equal(readerNarrow(content(1280), false, false), false)
  assert.equal(readerNarrow(content(1280), true, false), true)
  assert.equal(readerNarrow(content(1120), false, false), false)
  assert.equal(readerNarrow(content(1120), true, false), true)
  assert.equal(readerNarrow(content(911), false, false), true)
  assert.equal(readerNarrow(content(911), true, false), true)
})

test('the threshold band never flips the layout back and forth', () => {
  // With the panel open the panes need 980px after the 396px sidebar.
  assert.equal(readerNarrow(1375, true, true), true)
  assert.equal(readerNarrow(1376, true, true), false)
  // Without the panel the same band sits at 940/980 of the content width.
  assert.equal(readerNarrow(979, false, true), true)
  assert.equal(readerNarrow(980, false, true), false)
  assert.equal(readerNarrow(939, false, false), true)
  assert.equal(readerNarrow(940, false, false), false)
})

test('a closed side panel gives the panes the full content width', () => {
  assert.equal(readerNarrow(900, false, false), true)
  assert.equal(readerNarrow(1000, false, false), false)
  assert.equal(readerNarrow(1000, true, false), true)
})
