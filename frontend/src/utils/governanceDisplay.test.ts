import assert from 'node:assert/strict'
import test from 'node:test'
import type { Detail, DocumentGovernanceView } from '../api/lifecycle'
import { detailLifecycleState, verifiedLifecycleState } from './governanceDisplay'

const view: DocumentGovernanceView = {
  tenant_id: 7, knowledge_base_id: 'kb', document_id: 'doc',
  last_event_id: 'event', state: 'stale', verified: true,
}
const current = { state: 'active', last_event_id: 'event' } as const

test('display requires a verified lifecycle record and preserves a legacy event-backed state', () => {
  assert.equal(verifiedLifecycleState(view, current), 'stale')
  assert.equal(verifiedLifecycleState({ ...view, verified: false }, current), undefined)
  assert.equal(verifiedLifecycleState({ ...view, last_event_id: '' }, current), undefined)
  assert.equal(verifiedLifecycleState(undefined, current), 'active')
  assert.equal(verifiedLifecycleState(undefined, { ...current, degraded: true }), undefined)
  assert.equal(verifiedLifecycleState(undefined, { state: 'pending' }), undefined)
})

test('attachment detail identifies a state overridden by the main document', () => {
  const snapshot: Detail['snapshot'] = {
    current, effective_state: 'stale', attachment_parent_document_id: 'parent',
    annotations: { revision: 0, labels: {} }, review_overdue: false,
  }
  const detail: Detail = { snapshot, events: [], events_truncated: false, governance: view }
  assert.deepEqual(detailLifecycleState(detail), { state: 'stale', inherited: true })
  assert.deepEqual(detailLifecycleState({ ...detail, governance: { ...view, verified: false } }), { state: undefined, inherited: false })
})
