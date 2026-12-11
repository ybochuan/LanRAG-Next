import { get, put } from '@/utils/request'
import { invalidateCache } from './requestCache'

export type LifecycleState = 'pending'|'scheduled'|'active'|'stale'|'archived'|'superseded'|'failed'
export interface Annotations { revision:number; effective_from?:string|null; effective_until?:string|null; review_due?:string|null; labels:Record<string,string> }
export interface Rules {effective_delay_days:number;valid_days:number;review_days:number}
export interface ResolvedRules {rules:Rules;source:{tenant_id:number;knowledge_base_id:string};revision:number;token:string}
export interface DocumentFamily {id:string;label:string}
export interface DocumentGovernanceView {
  tenant_id: number
  knowledge_base_id: string
  document_id: string
  state: LifecycleState
  last_event_id?: string
  effective_from?: string
  effective_until?: string
  review_due?: string
  business_family?: DocumentFamily
  verified: boolean
  missing_facts?: string[]
  degraded_reason?: string
  last_synced_at?: string
}
export interface DocumentRow {document_id:string;parent_document_id?:string;parent_title?:string;attachment_sequence?:number;attachment_count?:number;matching_attachments?:number;search_match?:boolean;title?:string;native_title?:string;display_name?:string;mapping_status?:string;annex_original?:string;state:LifecycleState;last_event_id:string;annotations:Annotations;business_family?:DocumentFamily;degraded?:boolean;degraded_reason?:string;governance?:DocumentGovernanceView}
export type CleanupStatus='pending_cleanup'|'awaiting_confirmation'|'held'|'cleaned'|'failed'|'cancelled'
export interface CleanupTask {tenant_id:number;knowledge_base_id:string;document_id:string;title?:string;native_deleted_at?:string;first_observed_at:string;cleanup_due_at:string;status:CleanupStatus;effective_status:CleanupStatus;hold_until?:string;hold_reason?:string;retained_until?:string;can_confirm:boolean;can_cleanup_now:boolean;last_error?:string;revision:number;cleaned_at?:string}
export interface CleanupSummary {total:number;pending:number;awaiting:number;held:number;failed:number;due_soon:number;actionable:number}
export interface CleanupList {tasks:CleanupTask[];total:number;counts:Partial<Record<CleanupStatus,number>>;actionable:number}
export interface Overview {counts:Record<LifecycleState,number>;total:number;page:number;page_size:number;documents:DocumentRow[];rules:ResolvedRules;rule_revision:number;can_write:boolean;cleanup?:CleanupSummary;degraded?:boolean;degraded_reason?:string;list_mode?:'main';attachment_total?:number;orphan_total?:number;tag_filter_version?:number;tag_filter_applied?:boolean}
export interface WorkbenchSort {by:'title'|'state'|'family'|'effective_until';order:'asc'|'desc'}
export interface WorkbenchTagGroups {ordinary?:string[];state?:string[]}
interface AttachmentPage {list_mode:'children'|'orphans';documents:DocumentRow[];total:number;page:number;page_size:number}
export interface GovernanceTagHealth {ready:boolean;missing:string[];error?:string}
export interface GovernanceOutboxHealth {pending:number;processing:number;dead:number;blocked:number;blocked_documents:number;oldest_pending_seconds:number}
export interface GovernanceTagFailures {total:number;last_reason?:string;last_occurred_at?:string}
export interface GovernanceReconciliationHealth {state:'waiting'|'observed'|'retrying'|'core_waiting';phase?:'core'|'listing'|'observing';last_success_at?:string;next_retry_at?:string}
export interface GovernanceHealth {knowledge_base_id:string;tags:GovernanceTagHealth;outbox:GovernanceOutboxHealth;tag_failures:GovernanceTagFailures;reconciliation?:GovernanceReconciliationHealth}
export interface LifecycleEvent {event_id:string;from_state:string;to_state:string;reason:string;occurred_at:string;source_event_id?:string}
export interface Detail {snapshot:{current:{state:LifecycleState;last_event_id:string};effective_state?:LifecycleState;annotations:Annotations;review_overdue:boolean;attachment_parent_document_id?:string};events:LifecycleEvent[];events_truncated:boolean;evaluation_status?:string;business_family?:DocumentFamily|null;can_write?:boolean;governance?:DocumentGovernanceView}
export interface ReviewAlert {alert_id:string;document_id:string;review_due:string;delivery_state:string;delivered_at?:string;acknowledged_at?:string;unread?:boolean;title?:string;knowledge_base_id?:string}
export interface DependencyParent {knowledge_base_id:string;document_id:string;version_id:string;state:LifecycleState;effective_until?:string;review_due?:string}
export interface SupplementView {revision:number;declaration_id:string;status:string;parents:string[];parent_knowledge_base_ids:string[];assessment:{configured:boolean;reason?:string;parents:DependencyParent[];review_due?:string}}
export interface SupplementDetail {supplements:SupplementView;evaluation_status?:string}
interface Envelope<T> {success:boolean;data:T;error?:{code:string};workbench_tag_filter_version?:number}
const base=(kb:string)=>`/api/v1/knowledge-bases/${encodeURIComponent(kb)}/lifecycle`
async function unwrap<T>(request:Promise<unknown>):Promise<T>{
 const response=await request as Envelope<T>
 if(!response.success||!response.data)throw new Error(response.error?.code||'lifecycle_unavailable')
 return response.data
}
function governanceAnnotations(view: DocumentGovernanceView, kb: string, id: string, annotations: Annotations): Annotations {
  if (view.knowledge_base_id !== kb || view.document_id !== id) throw new Error('lifecycle_unavailable')
  return {
    ...annotations,
    effective_from: view.effective_from,
    effective_until: view.effective_until,
    review_due: view.review_due,
  }
}

function overviewRows<T extends {documents: DocumentRow[]}>(kb: string, data: T): T {
  return { ...data, documents: data.documents.map(row => {
    const view = row.governance
    if (!view) return row
    const annotations = governanceAnnotations(view, kb, row.document_id, row.annotations)
    return { ...row, state: view.state, annotations, business_family: view.business_family }
  }) }
}

export async function overview(kb: string, page: number, state: string, title = '', pageSize = 20, sort?: WorkbenchSort, groups?: WorkbenchTagGroups, signal?: AbortSignal) {
  const query = new URLSearchParams({page:String(page),page_size:String(pageSize),state,title})
  if (sort) {
    query.set('list_mode', 'main')
    query.set('sort_by', sort.by)
    query.set('sort_order', sort.order)
  }
  if (groups) query.set('tag_filter', JSON.stringify({ version: 2, groups }))
  const response = await get(`${base(kb)}?${query}`, { signal }) as Envelope<Overview>
  const data = await unwrap<Overview>(Promise.resolve(response))
  const supported = data.list_mode === 'main' && data.tag_filter_version === 2 && response.workbench_tag_filter_version === 2
  if (groups && (!supported || data.tag_filter_applied !== true)) throw new Error('tag_filter_unavailable')
  return overviewRows(kb, { ...data, tag_filter_version: supported ? 2 : undefined })
}

export async function overviewAttachments(kb: string, parent: string, page: number, title: string, pageSize = 20) {
  const list_mode = parent ? 'children' : 'orphans'
  const query = new URLSearchParams({list_mode,page:String(page),page_size:String(pageSize),title})
  if (parent) query.set('document_id', parent)
  const data = await unwrap<AttachmentPage>(get(`${base(kb)}?${query}`))
  if (data.list_mode !== list_mode) throw new Error('lifecycle_unavailable')
  return overviewRows(kb, data)
}

async function readDetail(request: Promise<unknown>, kb: string, id: string): Promise<Detail> {
  const detail = await unwrap<Detail>(request)
  const view = detail.governance
  if (!view) return detail
  const annotations = governanceAnnotations(view, kb, id, detail.snapshot.annotations)
  return {
    ...detail,
    business_family: view.business_family ?? null,
    snapshot: { ...detail.snapshot, effective_state: view.state, annotations },
  }
}
// authority reads only the caller's write permission; views that need just
// can_write avoid the counts, document page and annotations of overview.
export const authority=(kb:string)=>unwrap<{can_write:boolean;tenant_id:number;knowledge_base_id:string}>(get(`${base(kb)}/authority`))
export const documentDetail=(kb:string,id:string,fresh=false)=>readDetail(get(`${base(kb)}/documents/${encodeURIComponent(id)}`,fresh?{headers:{'Cache-Control':'no-cache'}}:undefined),kb,id)
export const saveAnnotations=(kb:string,id:string,expected_revision:number,annotations:Annotations)=>readDetail(put(`${base(kb)}/documents/${encodeURIComponent(id)}`,{expected_revision,annotations}),kb,id).then(value=>{invalidateCache('document-picker-active');return value})
export const saveRules=(kb:string,expected_revision:number,rules:Rules)=>unwrap<{rules:ResolvedRules;rule_revision:number}>(put(`${base(kb)}/rules`,{expected_revision,rules})).then(value=>{invalidateCache('document-picker-active');return value})
export const reviews=(kb:string)=>unwrap<{alerts:ReviewAlert[];truncated:boolean}>(get(`${base(kb)}/reviews`))
export const cleanupList=(kb:string,page=1,pageSize=20,state='')=>unwrap<CleanupList>(get(`${base(kb)}/business/cleanup_list?${new URLSearchParams({page:String(page),page_size:String(pageSize),state})}`))
export const holdCleanup=(kb:string,id:string,expectedRevision:number,days:number,reason:string,operationId:string)=>unwrap<CleanupTask>(put(`${base(kb)}/business/cleanup_hold`,{expected_revision:expectedRevision,operation_id:operationId,business:{id,payload:{hold_days:days,reason}}}))
export const confirmCleanup=(kb:string,id:string,expectedRevision:number,operationId:string)=>unwrap<CleanupTask>(put(`${base(kb)}/business/cleanup_confirm`,{expected_revision:expectedRevision,operation_id:operationId,business:{id,payload:{}}}))
// acknowledgeReview marks one review reminder read in the message centre.
// The server keeps the first read time, so a repeated click is harmless.
export const acknowledgeReview=(kb:string,alertId:string)=>
  unwrap<{alert_id:string;acknowledged:boolean}>(put(`${base(kb)}/business/notification_ack`,{operation_id:`ack-${alertId}`,expected_revision:0,business:{id:alertId,payload:{}}})).then(value=>{invalidateCache('document-picker-active');return value})
export const supplements=(kb:string,id:string)=>unwrap<SupplementDetail>(get(`${base(kb)}/documents/${encodeURIComponent(id)}/supplements`))
export const saveSupplements=(kb:string,id:string,body:{expected_revision:number;operation_id:string;parents:string[];parent_knowledge_base_ids?:string[]})=>unwrap<SupplementDetail>(put(`${base(kb)}/documents/${encodeURIComponent(id)}/supplements`,body)).then(value=>{invalidateCache('document-picker-active');return value})
// governanceHealth reports the read-only tag-precondition and outbox state of
// one knowledge base; retryBlocked releases only items parked by tag_precondition.
export const governanceHealth=(kb:string)=>unwrap<GovernanceHealth>(get(`${base(kb)}/governance-health`))
export const retryBlocked=(kb:string)=>unwrap<{retried:number}>(put(`${base(kb)}/governance-health/retry`,{expected_revision:0}))
