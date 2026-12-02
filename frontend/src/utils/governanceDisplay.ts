import type { Detail, DocumentGovernanceView, LifecycleState } from '@/api/lifecycle'

export function verifiedLifecycleState(
  governance: DocumentGovernanceView | undefined,
  current: { state?: LifecycleState; last_event_id?: string; degraded?: boolean },
): LifecycleState | undefined {
  if (governance) return governance.verified === true && governance.last_event_id ? governance.state : undefined
  if (!current.degraded && current.last_event_id) return current.state
}

export function detailLifecycleState(detail: Detail) {
  const { current, effective_state, attachment_parent_document_id } = detail.snapshot
  const state = verifiedLifecycleState(detail.governance, { ...current, state: effective_state || current.state })
  return {
    state,
    inherited: Boolean(state && attachment_parent_document_id && state !== current.state),
  }
}
