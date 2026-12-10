import assert from 'node:assert/strict'
import test from 'node:test'
import { createReaderResume } from './readerResume'
import type { ReaderDocument } from './model'

const a = { kb: 'library', id: 'a' }
const b = { kb: 'library', id: 'b' }
const position = (unit: string, index: number, count = 10) => ({ unit, index, count })
const start = (cache: ReturnType<typeof createReaderResume>, doc: ReaderDocument, fingerprint: string | undefined = 'hash', signal = new AbortController().signal) =>
  cache.open(doc, fingerprint, signal)

test('reopening restores each document and navigation unit independently', () => {
  const cache = createReaderResume()
  const leftLifetime = new AbortController()
  start(cache, a, 'hash', leftLifetime.signal)?.remember(position('page', 3))
  start(cache, b)?.remember(position('sheet', 5))
  leftLifetime.abort()
  assert.equal(start(cache, a)?.restore(position('page', 0)), 3)
  assert.equal(start(cache, b)?.restore(position('sheet', 0)), 5)
  assert.equal(start(cache, b)?.restore(position('slide', 0)), undefined)
})

test('version, kind, library, hash, and unknown identity never share a position', () => {
  const cache = createReaderResume()
  const pinned = { ...a, version: 'v1' }
  start(cache, pinned)?.remember(position('page', 2))
  assert.equal(start(cache, pinned)?.restore(position('page', 0)), 2)
  for (const changed of [a, { ...pinned, version: 'v2' }, { ...pinned, kb: 'new' }, { ...pinned, kind: 'correction' as const }]) {
    assert.equal(start(cache, changed)?.restore(position('page', 0)), undefined)
  }
  assert.equal(start(cache, pinned, 'new-hash')?.restore(position('page', 0)), undefined)
  assert.equal(start(cache, pinned, '')?.restore(position('page', 0)), undefined)
})

test('scope clear and canceled loads fence old acknowledgements', () => {
  const cache = createReaderResume()
  const scope = start(cache, a)
  scope?.remember(position('page', 4))
  cache.clear()
  scope?.remember(position('page', 8))
  assert.equal(start(cache, a)?.restore(position('page', 0)), undefined)
  const load = new AbortController()
  const stale = start(cache, a, 'hash', load.signal)
  start(cache, a)?.remember(position('page', 3))
  load.abort()
  stale?.remember(position('page', 7))
  assert.equal(start(cache, a)?.restore(position('page', 0)), 3)
})

test('invalid or out-of-range indices and unsupported units are ignored without clamping', () => {
  const cache = createReaderResume()
  start(cache, a)?.remember(position('page', 6))
  for (const bad of [-1, 10, 1.2, Infinity, NaN]) start(cache, a)?.remember(position('page', bad))
  start(cache, a)?.remember(position('text', 2))
  assert.equal(start(cache, a)?.restore(position('page', 0, 6)), undefined)
  assert.equal(start(cache, a)?.restore(position('page', 0, 9)), 6)
})

test('explicit original anchors or even unverified citations take precedence over resume', () => {
  const cache = createReaderResume()
  start(cache, a)?.remember(position('page', 4))
  const signal = new AbortController().signal
  assert.equal(cache.open(a, 'hash', signal, true), undefined)
  assert.equal(cache.open(a, 'hash', signal, false)?.restore(position('page', 0)), 4)
})

test('the restore ignores bootstrap acknowledgements until the intended jump or an alternative position arrives', () => {
  const cache = createReaderResume()
  const recording = start(cache, a)!
  recording.remember(position('page', 4))
  const reopening = start(cache, a)!
  assert.equal(reopening.restore(position('page', 0)), 4)
  reopening.remember(position('page', 0))
  assert.equal(start(cache, a)?.restore(position('page', 0)), 4)
  reopening.remember(position('page', 4))
  reopening.remember(position('page', 0))
  assert.equal(start(cache, a)?.restore(position('page', 3)), 0)
})

test('a position handle refuses work while the signed-in scope is not current', () => {
  let live = true
  const cache = createReaderResume(() => live)
  const session = start(cache, a)!
  live = false
  session.remember(position('page', 6))
  assert.equal(start(cache, a), undefined)
  live = true
  assert.equal(start(cache, a)?.restore(position('page', 0)), undefined)
})
