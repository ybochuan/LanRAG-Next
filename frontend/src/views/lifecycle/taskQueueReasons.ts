const reasonKeys = {
  review: 'workbench.tasks.reasonFeedbackReview',
  needs_evidence: 'workbench.tasks.reasonNeedsEvidence',
  confirm_activation: 'workbench.tasks.reasonConfirmActivation',
  sample_review: 'workbench.tasks.reasonSampleReview',
  revision_review: 'workbench.tasks.reasonRevisionReview',
  revision_publish: 'workbench.tasks.reasonRevisionPublish',
  revision_resume: 'workbench.tasks.reasonRevisionResume',
  split_review: 'workbench.tasks.reasonSplitReview',
  split_members: 'workbench.tasks.reasonSplitMembers',
} as const

export function taskQueueReasonKey(code?: string): string | undefined {
  if (!code || !Object.prototype.hasOwnProperty.call(reasonKeys, code)) return undefined
  return reasonKeys[code as keyof typeof reasonKeys]
}
