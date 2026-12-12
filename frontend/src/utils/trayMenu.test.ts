import assert from 'node:assert/strict'
import test from 'node:test'
import { menuMetric, colorRef, menuLabels } from './trayMenu'

test('desktop theme maps resolved CSS values to COLORREF and physical metrics', () => {
  assert.equal(colorRef([7, 192, 95]), 0x5fc007)
  assert.equal(menuMetric(' 150ms', 0), 150)
  assert.equal(menuMetric('0.12s', 0), 120)
  assert.equal(menuMetric('13px', 0), 13)
  assert.equal(menuMetric('unset', 8), 8)
})

test('the five menu commands are in shell order, not translated action identifiers', () => {
  assert.deepEqual(menuLabels(key => key), [
    'trayClose.open', 'trayClose.ask', 'trayClose.background', 'trayClose.confirm', 'trayClose.exit…',
  ])
})
