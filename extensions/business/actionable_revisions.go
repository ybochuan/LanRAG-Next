package business

const WorkbenchActionable = "workbench-actionable"

// Keep the batch as the navigation target for split publications. Approval,
// publication and retries are still explicit actions on the existing detail.
// Leases are issued as UTC RFC3339Nano. Comparing their UTC representations
// without the Z preserves fractional precision even across a whole second.
const actionableRevisionPredicate = ` AND (
 records.status='pending_review' OR
 ((json_extract(records.details,'$.record_kind') <> 'split_batch' OR records.status='approved')
 AND (json_extract(records.details,'$.record_kind'), records.proposal_id) IN (
 SELECT CASE WHEN m.proposal_id IS NULL THEN 'revision' ELSE 'split_batch' END, COALESCE(m.batch_id,p.proposal_id)
 FROM ext_revision_proposals p LEFT JOIN ext_revision_split_parts m USING(tenant_id,knowledge_base_id,proposal_id)
 WHERE p.tenant_id=? AND p.knowledge_base_id=?
 AND p.status IN ('approved','publishing','publish_failed','indexed')
 AND (p.publish_lease_until IS NULL OR
     (p.publish_lease_until GLOB '????-??-??T??:??:??*Z' AND julianday(p.publish_lease_until) IS NOT NULL
       AND rtrim(p.publish_lease_until,'Z')<=?))
 )))`

func actionableRevisionReason(kind any, status string) string {
	if kind == "split_batch" {
		if status == "pending_review" {
			return "split_review"
		}
		return "split_members"
	}
	switch status {
	case "pending_review":
		return "revision_review"
	case "approved":
		return "revision_publish"
	default:
		return "revision_resume"
	}
}
