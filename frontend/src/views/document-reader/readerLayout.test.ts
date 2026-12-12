import assert from 'node:assert/strict'
import test from 'node:test'
import { readerNarrow, readerTitleParts } from './readerLayout'

const content = (viewport: number) => viewport - 64

test('two panes stay side by side only while each keeps a readable width', () => {
  assert.equal(readerNarrow(content(1366), false, false, 396), false)
  assert.equal(readerNarrow(content(1366), true, false, 396), true)
  assert.equal(readerNarrow(content(1280), false, false, 396), false)
  assert.equal(readerNarrow(content(1280), true, false, 396), true)
  assert.equal(readerNarrow(content(1120), false, false, 396), false)
  assert.equal(readerNarrow(content(1120), true, false, 396), true)
  assert.equal(readerNarrow(content(911), false, false, 396), true)
  assert.equal(readerNarrow(content(911), true, false, 396), true)
})

test('the threshold band never flips the layout back and forth', () => {
  // With the panel open the panes need 980px after the 396px sidebar.
  assert.equal(readerNarrow(1375, true, true, 396), true)
  assert.equal(readerNarrow(1376, true, true, 396), false)
  // Without the panel the same band sits at 940/980 of the content width.
  assert.equal(readerNarrow(979, false, true, 396), true)
  assert.equal(readerNarrow(980, false, true, 396), false)
  assert.equal(readerNarrow(939, false, false, 396), true)
  assert.equal(readerNarrow(940, false, false, 396), false)
})

test('a closed side panel gives the panes the full content width', () => {
  assert.equal(readerNarrow(900, false, false, 396), true)
  assert.equal(readerNarrow(1000, false, false, 396), false)
  assert.equal(readerNarrow(1000, true, false, 396), true)
})

test('14px root with an 8px gap does not discard 52px of reading space', () => {
  assert.equal(readerNarrow(1306, true, false, 344), false)
  assert.equal(readerNarrow(1283, true, false, 344), true)
  assert.equal(readerNarrow(1323, true, true, 344), true)
  assert.equal(readerNarrow(1324, true, true, 344), false)
  assert.equal(readerNarrow(940, false, false, 344), false)
})

test('the comparison label retains the year at the end and the complete accessible title', () => {
  const title = '关于印发城市公共图书馆跨区通借通还服务管理实施细则的通知（2026年修订版）'
  const parts = readerTitleParts(title)
  assert.equal(parts.join(''), title)
  assert.ok(parts[0].startsWith('关于'))
  assert.ok(parts[1].endsWith('（2026年修订版）'))
  assert.deepEqual(readerTitleParts('简短标题'), ['简短标题'])
})
