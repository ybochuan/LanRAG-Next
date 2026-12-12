import { get, post, put } from '@/utils/request'
import { batchQueryKnowledge, getKnowledgeDetailsCon } from '@/api/knowledge-base'
import { cached, cacheKey, invalidateCache } from './requestCache'
import type { SourceLocateRequest } from '@/utils/sourceLocator'
import type { FamilyActivity, SuggestionPolicy } from './families'

export type BusinessKind = 'relation' | 'feedback' | 'guidance' | 'revision'
export type BusinessSection = 'associations' | 'feedback-governance' | 'revisions'
export type FamilyAction = 'family_create' | 'family_member_add' | 'family_member_remove'
  | 'family_replace_create' | 'family_replace_approve' | 'family_replace_cancel' | 'family_replace_history'
  | 'family_head_recover' | 'family_backfill_apply'
  | 'family_suggestion_scan' | 'family_suggestion_confirm' | 'family_suggestion_ignore' | 'family_suggestion_policy_set'
export type BusinessAction = 'relation_declare' | 'relation_confirm' | 'relation_revoke'
  | 'repeal_create' | 'repeal_approve' | 'repeal_cancel'
  | 'clause_create' | 'clause_confirm' | 'clause_resolve' | 'clause_revoke'
  | 'feedback_create' | 'feedback_approve' | 'feedback_reject' | 'feedback_quarantine'
  | 'feedback_record_only' | 'feedback_needs_evidence'
  | 'feedback_activate' | 'feedback_withdraw' | 'feedback_sample_review'
  | 'guidance_seed' | 'guidance_quarantine_topic'
  | 'revision_create' | 'revision_create_binary' | 'revision_bind_binary' | 'revision_approve' | 'revision_reject' | 'revision_publish'
  | 'split_create' | 'split_approve' | 'split_reject'
export interface SplitPartInput { title: string; text: string }
export interface ClauseAnchor { chunk_id: string; content_hash: string }
export interface ClauseChunk {
  id: string; knowledge_id: string; knowledge_base_id: string
  content: string; chunk_index: number
}
export interface SplitPartRecord {
  id: string; title: string; proposed_patch: string; revision: number; status: string
  target_document_id?: string; target_knowledge_base_id?: string; publish_error?: string
}
export interface BusinessPayload {
  family_label?: string; business_family_id?: string; family_revision?: number; reason?: string
  legacy_family_id?: string; backfill_fingerprint?: string
  replacement_ids?: string[]; history_fingerprint?: string
  suggestion_policy?: Omit<SuggestionPolicy, 'revision'>
  document_id?: string; target_document_id?: string; target_knowledge_base_id?: string; edge_type?: string
  text?: string; topic?: string; risk?: string; negative?: boolean
  second_confirmation?: boolean; guidance_ids?: string[]
  sample_decision?: 'passed' | 'failed'; review_note?: string
  similarity?: number; declaration?: number; structure?: number
  split_parts?: SplitPartInput[]
  effective_at?: string
  source_clause?: ClauseAnchor; target_clause?: ClauseAnchor
  applies_when?: string; applies_project?: string; resolution?: string
  supersedes_correction_id?: string; supersedes_correction_revision?: number
  reviewed_correction_peers?: { id: string; revision: number }[]
}
export type AnnotationCheckOutcome = 'sent' | 'matched' | 'source_mismatch' | 'cooling_down'
  | 'awaiting_activation' | 'budget_or_limit' | 'withdrawn' | 'quarantined' | 'guidance_unavailable'
export interface AnnotationCheck { outcome: AnnotationCheckOutcome; checked_at: string }
export interface BusinessRecord {
  id: string; revision: number; status: string; text?: string; topic?: string
  risk?: string; ready_at?: string | null; confidence?: number; source?: string
  sample_decision?: string | null; sample_selected_at?: string | null; sample_reviewed_at?: string | null
  knowledge_base_id?: string; document_id?: string; target_document_id?: string; target_knowledge_base_id?: string; edge_type?: string
  source_document_id?: string; source_version_id?: string; target_version_id?: string
  effective_at?: string; applied_at?: string | null; effective_from?: string | null; effective_until?: string | null
  source_clause?: ClauseAnchor; target_clause?: ClauseAnchor
  applies_when?: string; resolution?: string; decision_note?: string
  resolved_by?: string; resolved_at?: string | null; pins_current?: boolean; review_reason?: string
  proposed_patch?: string; guidance_ids?: string[]; publication_key?: string
  publish_error?: string; family_id?: string
  record_kind?: 'revision' | 'split_batch' | 'split_part'
  split_id?: string; split_title?: string; split_parts?: SplitPartRecord[]
  feedback_context?: AnswerFeedbackContext
  rating?: AnswerFeedbackContext['rating']; reason?: string; submitted_at?: string
  reviewed_guidance?: string
  workbench_reason?: string
  citation_document_ids?: string[]
  citation_chunks?: FeedbackCitationChunk[]
  feedback_anchor?: FeedbackCitationChunk
  annotation_checks?: AnnotationCheck[]
  evidence_required?: boolean
}
export interface BusinessResult { review_knowledge_base_id?: string; id: string; revision: number; status: string; target_document_id?: string }
export interface BusinessBody { operation_id: string; expected_revision: number; business: { id?: string; payload: BusinessPayload } }
export interface RelatedDocument { knowledge_base_id: string; document_id: string; edge_type: string; direction: string; confidence: number; relation_id?: string }
interface Envelope<T> { success: boolean; data: T; error?: { code?: string } }
const base = (kb: string) => `/api/v1/knowledge-bases/${encodeURIComponent(kb)}/lifecycle/business/`
function cacheTenant(){try{return localStorage.getItem('weknora_selected_tenant_id')||localStorage.getItem('weknora_tenant')||''}catch{return ''}}
async function unwrap<T>(request: Promise<unknown>): Promise<T> {
  const response = await request as Envelope<T>
  if (!response.success || response.data === null || response.data === undefined) throw new Error(response.error?.code || 'business_unavailable')
  return response.data
}
export const list = async (kb: string, kind: BusinessKind, page = 1, id = '', state = '') => {
  const request = get(`${base(kb)}${kind}_list?${new URLSearchParams({page:String(page),page_size:'20',id,...(state?{state}:{})})}`)
  if (kind === 'revision' && !id && state === 'workbench-actionable') {
    const result = await unwrap<{state: string; items: BusinessRecord[]}>(request)
    // Old hosts ignore this selector and return the complete history as an array.
    if (result.state !== state || !Array.isArray(result.items)) throw new Error('business_actionable_unavailable')
    return result.items
  }
  return unwrap<BusinessRecord[]>(request)
}
export interface RevisionImpact {
  relation_id: string
  document_id: string
  document_title: string
  edge_type: string
  direction: 'outgoing'
  basis_document_id: string
  basis_title: string
  basis_version_id: string
  replacement_document_id: string
  replacement_title: string
  replacement_version_id: string
  attachment_revision_id?: string
  review_reason: 'basis_version_changed'
}
export async function revisionImpact(kb: string, page: number, pageSize: number) {
  const query = new URLSearchParams({ state: 'workbench-revision-impact', page: String(page), page_size: String(pageSize) })
  const result = await unwrap<{ items: RevisionImpact[]; total: number }>(get(`${base(kb)}relation_list?${query}`))
  if (!Array.isArray(result.items) || !Number.isSafeInteger(result.total)) throw new Error('business_unavailable')
  return result
}
export type RevisionAttachmentStatus = 'retained' | 'replacement_candidate' | 'added' | 'review_removed' | 'unverified' | 'manual' | 'shared_template'
export interface RevisionAttachmentComparison {
  complete: boolean
  changes: { status: RevisionAttachmentStatus; previous?: string; next?: string }[]
  source_version_id: string
  target_version_id: string
}
export async function revisionAttachmentComparison(kb: string, id: string) {
  const query = new URLSearchParams({ state: 'workbench-revision-attachments', id })
  const data = await unwrap<RevisionAttachmentComparison>(get(`${base(kb)}revision_list?${query}`))
  const statuses = new Set(['retained', 'replacement_candidate', 'added', 'review_removed', 'unverified', 'manual', 'shared_template'])
  if (typeof data.complete !== 'boolean' || !data.source_version_id || !data.target_version_id ||
      !Array.isArray(data.changes) || data.changes.some(row => !row || !statuses.has(row.status))) throw new Error('business_unavailable')
  return data
}
export type CorrectionState = 'active' | 'all' | 'withdrawn' | 'superseded' | 'inactive'
export interface CorrectionDocumentSummary {
  knowledge_base_id: string
  document_id: string
  version_id: string
  document_title: string
  file_name: string
  active_count: number
  last_approved_at: string
}
export interface CorrectionReference {
  id: string
  revision: number
  document_id: string
  version_id: string
  chunk_id: string
}
export type CorrectionRevisionReference = Omit<CorrectionReference, 'chunk_id'>
export interface CorrectionRevisionSource extends CorrectionRevisionReference {
  title: string
  type: 'manual' | 'file'
}
export interface CorrectionItem extends CorrectionReference {
  applies_when: string
  applies_project?: string
  correction: string
  state: Exclude<CorrectionState, 'all'>
  approved_at: string
  effective_at: string
}
export interface CorrectionDocument extends CorrectionDocumentSummary {
  markdown: string
  items: CorrectionItem[]
}
export interface CorrectionFilters {
  document_id?: string
  version_id?: string
  query?: string
  state: CorrectionState
  approved_from?: string
  approved_to?: string
}
export interface CorrectionPage {
  items: CorrectionDocumentSummary[]
  total: number
  page: number
  page_size: number
}
export function correctionDocuments(kb: string, filters: CorrectionFilters, page: number) {
  const query = new URLSearchParams({ page: String(page), page_size: '20' })
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value)
  }
  return unwrap<CorrectionPage>(get(`${base(kb)}correction_documents?${query}`))
}
export function correctionDocument(kb: string, document_id: string, version_id: string, state: CorrectionState = 'active') {
  const query = new URLSearchParams({ document_id, version_id, state })
  return unwrap<CorrectionDocument>(get(`${base(kb)}correction_document?${query}`))
}
export function correctionMarkdown(kb: string, document_id: string, version_id: string, state: CorrectionState) {
  const query = new URLSearchParams({ document_id, version_id, state })
  type Download = Pick<CorrectionDocument, 'knowledge_base_id' | 'document_id' | 'version_id' | 'file_name' | 'markdown'>
  return unwrap<Download>(get(`${base(kb)}correction_markdown?${query}`))
}
export async function verifyCorrectionRevision(kb: string, correction: CorrectionRevisionReference) {
  const result = await correctionDocument(kb, correction.document_id, correction.version_id)
  if (result.knowledge_base_id !== kb || result.document_id !== correction.document_id || result.version_id !== correction.version_id ||
    !result.items.some(item => item.id === correction.id && item.revision === correction.revision && item.state === 'active' &&
      item.document_id === correction.document_id && item.version_id === correction.version_id)) {
    throw new Error('correction_unavailable')
  }
  return result.document_title
}
export const documentRecords = (kb: string, doc: string, kind: 'relation' | 'revision', page: number, id = '') =>
  unwrap<BusinessRecord[]>(get(`${base(kb)}related?${new URLSearchParams({
    state: kind === 'relation' ? 'workbench-relations' : 'workbench-revisions',
    document_id: doc, page: String(page), page_size: '20', id,
  })}`))
export interface RelationFilters { edgeType: string; status: string; documentId: string }
export function relationRecords(kb: string, page: number, filters: RelationFilters, documentId = '', id = '') {
  const endpoint = documentId || filters.documentId
  const state = !id && (filters.edgeType || filters.status)
    ? `workbench-relations:${filters.edgeType}:${filters.status}`
    : 'workbench-relations'
  if (!endpoint) return list(kb, 'relation', page, id, state)
  return unwrap<BusinessRecord[]>(get(`${base(kb)}related?${new URLSearchParams({
    state, document_id: endpoint, page: String(page), page_size: '20', id,
  })}`))
}
export const documentActivity = (kb:string, doc:string, page:number) =>
  unwrap<FamilyActivity[]>(get(`${base(kb)}related?${new URLSearchParams({
    state:'workbench-activity',document_id:doc,page:String(page),page_size:'20',
  })}`))
export interface UnlinkedMention extends ClauseAnchor {
  document_id: string
  title: string
  excerpt: string
  match: 'document_number' | 'title'
  file_hash?: string
  source_locators?: unknown
}
export interface UnlinkedMentionPage {
  items: UnlinkedMention[]
  total?: number
  coverage: 'complete' | 'available_only' | 'incomplete' | 'ambiguous_title' | 'no_identifier'
}
export async function unlinkedMentions(kb: string, doc: string, page: number, signal: AbortSignal) {
  const query = new URLSearchParams({ state: 'workbench-unlinked-mentions', document_id: doc, page: String(page), page_size: '20' })
  type WireMention = Omit<UnlinkedMention, 'title' | 'excerpt' | 'source_locators'> & { evidence: string }
  const result = await unwrap<Omit<UnlinkedMentionPage, 'items'> & { items: WireMention[] }>(get(`${base(kb)}related?${query}`, { signal }))
  if (!Array.isArray(result.items) || !['complete', 'available_only', 'incomplete', 'ambiguous_title', 'no_identifier'].includes(result.coverage))
    throw new Error('business_unavailable')
  const prefix = 'data:application/json;base64,'
  const items = result.items.map(({ evidence, ...item }): UnlinkedMention => {
    if (typeof evidence !== 'string' || !evidence.startsWith(prefix)) throw new Error('business_unavailable')
    const bytes = Uint8Array.from(atob(evidence.slice(prefix.length)), byte => byte.charCodeAt(0))
    const value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes))
    if (typeof value?.title !== 'string' || typeof value?.excerpt !== 'string' || !value.excerpt) throw new Error('business_unavailable')
    return { ...item, title: value.title, excerpt: value.excerpt, source_locators: value.source_locators }
  })
  return { ...result, items }
}
export const write = async (kb: string, action: BusinessAction | FamilyAction, body: BusinessBody) => {
  const result = await unwrap<BusinessResult>(put(`${base(kb)}${action}`, body))
  invalidateCache('document-picker-active')
  invalidateCache('doc-titles')
  return result
}
export type AnswerFeedbackRating = 'like' | 'dislike' | 'supplement' | 'correction'
export type AnswerFeedbackReason = 'inaccurate' | 'incomplete' | 'missing_sources' | 'other'
// Display metadata only. Core must recheck the opaque handle at preview and submission.
export interface FeedbackCitationChoice {
  selection_handle: string
  reference_index: number
  knowledge_base_name: string
  document_title: string
  location_label?: string
  version_label?: string
  submission_state?: 'submitted'
}
export interface AnswerFeedbackSnapshot {
  citation_choices_unavailable?: boolean
  citation_choices?: FeedbackCitationChoice[]
  selected_citation?: FeedbackCitationChoice & { excerpt: string }
  question?: string
  answer_excerpt?: string
  question_truncated?: boolean
  answer_truncated?: boolean
  snapshot_restricted?: boolean
  snapshot_digest?: string
}
export interface AnswerFeedbackContext extends AnswerFeedbackSnapshot {
  citation_scoped?: boolean
  rating: AnswerFeedbackRating | 'incorrect' | 'suggestion' | 'helpful'
  suggested_revision?: string
}
export interface FeedbackCitationChunk extends ClauseAnchor {
  applies_project?: string
  document_id: string
  version_id: string
  chunk_index: number
}
export interface AnswerFeedbackPayload {
  selection_handle?: string
  operation_id: string
  rating: AnswerFeedbackRating
  text?: string
  reason?: AnswerFeedbackReason
  snapshot_digest: string
}
const feedbackInboxPath = '/api/v1/messages/feedback'
const answerFeedbackPath = (sessionId: string, messageId: string) =>
  `/api/v1/messages/${encodeURIComponent(sessionId)}/${encodeURIComponent(messageId)}/feedback`
export const previewAnswerFeedback = (sessionId: string, messageId: string, selection?: string) =>
  unwrap<AnswerFeedbackSnapshot>(get(answerFeedbackPath(sessionId, messageId) + (selection ? '?' + new URLSearchParams({selection_handle: selection}) : '')))
export const captureAnswerFeedback = (sessionId: string, messageId: string, payload: AnswerFeedbackPayload) =>
  unwrap<BusinessResult>(post(answerFeedbackPath(sessionId, messageId), payload))
export const listUnscopedFeedback = (page = 1, id = '', state = '') =>
  unwrap<BusinessRecord[]>(get(`${feedbackInboxPath}?${new URLSearchParams({page:String(page),page_size:'20',id,state})}`))
export type UnscopedFeedbackAction = 'feedback_record_only' | 'feedback_needs_evidence' | 'feedback_reject'
export const reviewUnscopedFeedback = (action: UnscopedFeedbackAction, body: BusinessBody) =>
  unwrap<BusinessResult>(put(`${feedbackInboxPath}/${encodeURIComponent(body.business.id || '')}`, {
    operation_id: body.operation_id, expected_revision: body.expected_revision, action,
  }))
export const related = (kb: string, document: string) => unwrap<RelatedDocument[]>(get(`${base(kb)}related?document_id=${encodeURIComponent(document)}`))

export async function clauseChunks(kb: string, document: string, page: number) {
  const response = await getKnowledgeDetailsCon(encodeURIComponent(document), page) as Envelope<ClauseChunk[]> & { total: number; page_size: number }
  if (!response?.success || response.page_size < 1 || !Number.isFinite(response.total)) throw new Error('clause_chunks_unavailable')
  return {
    rows: (response.data || []).filter(row => row.knowledge_base_id === kb && row.knowledge_id === document && typeof row.content === 'string' && row.content.trim()),
    hasNext: page * response.page_size < response.total,
  }
}

export async function clauseAnchor(chunk: ClauseChunk): Promise<ClauseAnchor> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(chunk.content))
  return { chunk_id: chunk.id, content_hash: Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join('') }
}

export async function clauseEvidence(kb: string, document: string, expected: ClauseAnchor) {
  const chunk = await unwrap<ClauseChunk>(get(`/api/v1/chunks/by-id/${encodeURIComponent(expected.chunk_id)}`))
  if (chunk.id !== expected.chunk_id || chunk.knowledge_base_id !== kb || chunk.knowledge_id !== document || typeof chunk.content !== 'string') return
  if ((await clauseAnchor(chunk)).content_hash === expected.content_hash) return chunk.content
}

export async function verifiedMentionLocation(mention: UnlinkedMention): Promise<SourceLocateRequest | undefined> {
  if (!mention.file_hash || !mention.source_locators) return
  const { parseSourceLocators } = await import('@/utils/sourceLocator')
  const locators = parseSourceLocators(mention.source_locators).filter(locator => locator.source_hash === mention.file_hash)
  if (locators.length) return { locators, quotes: [mention.excerpt], token: Date.now() }
}

export async function documentTitle(kb: string, id: string): Promise<string> {
  const value = await unwrap<{ title: string; knowledge_base_id: string }>(get(`/api/v1/knowledge/${encodeURIComponent(id)}`))
  return value.knowledge_base_id === kb ? value.title : id
}

/**
 * Resolves a set of document titles in one native batch request instead of
 * issuing one GET /api/v1/knowledge/:id per document.
 */
export async function documentTitles(kb: string, ids: string[]): Promise<Record<string, string>> {
  const unique = [...new Set(ids.filter((id): id is string => typeof id === 'string' && !!id))].sort()
  if (!unique.length) return {}
  return cached(cacheKey('doc-titles', cacheTenant(), kb, unique), async () => {
    const query = new URLSearchParams()
    for (const id of unique) query.append('ids', id)
    const response = await batchQueryKnowledge(query.toString(), kb) as {
      success?: boolean
      data?: Array<{ id: string; title: string; knowledge_base_id: string }>
    }
    const result: Record<string, string> = {}
    if (!response?.success || !Array.isArray(response.data)) return result
    for (const row of response.data) {
      if (row && row.knowledge_base_id === kb && typeof row.title === 'string') result[row.id] = row.title
    }
    return result
  }, 60_000)
}
