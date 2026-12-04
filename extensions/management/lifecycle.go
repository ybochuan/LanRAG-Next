package management

import (
	"context"
	"errors"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/outbox"
	"github.com/ybochuan/LanRAG-Next/extensions/review"
)

func (s *Server) executeLifecycle(ctx context.Context, r Request) (any, error) {
	c := lifecycle.NewConfiguration(s.db)
	m := lifecycle.NewMachine(s.db, time.Now)
	scope := lifecycle.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.DocumentID}
	switch r.Action {
	case "supplements", "put_supplements":
		snap, e := m.Snapshot(ctx, scope)
		if e != nil {
			return nil, errDatabase
		}
		if snap.Current.State == "" {
			return nil, errNotFound
		}
		supplements := lineage.NewSupplements(s.db, s.sources, time.Now)
		ds := dependencies.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID, DocumentID: r.DocumentID}
		var receipt *lineage.SupplementReceipt
		evaluation := "unchanged"
		if r.Action == "put_supplements" {
			readable := s.readableKnowledgeBases(r)
			unreadable, e := s.unreadableSupplementParents(ctx, r, readable)
			if e != nil {
				return nil, errDatabase
			}
			if unreadable {
				// The editor rebuilds a declaration from the parents it can see, so
				// saving a filtered view would silently delete unreadable parents.
				return nil, lineage.ErrConflict
			}
			if s.sources == nil {
				return nil, errDatabase
			}
			saved, e := supplements.Put(ctx, lineage.SupplementCommand{Scope: ds, ActorID: r.ActorID, OperationID: r.OperationID, ExpectedRevision: r.ExpectedRevision, Parents: r.Parents, ParentKnowledgeBaseIDs: r.ParentKnowledgeBaseIDs})
			if e != nil {
				return nil, e
			}
			receipt = &saved
			evaluation = "evaluated"
			if e = m.Reevaluate(ctx, scope); e != nil {
				evaluation = "pending"
			}
		}
		view, e := supplements.Get(ctx, ds)
		if e != nil {
			return nil, errDatabase
		}
		return map[string]any{"supplements": readableSupplementView(view, s.readableKnowledgeBases(r)), "receipt": receipt, "evaluation_status": evaluation}, nil
	case "overview":
		return s.overview(ctx, r)
	case "authority":
		// The caller already resolved authorization from the native JWT/KB grant.
		// Return only that decision: views which merely need can_write no longer
		// pay for the overview counts, document page, annotations and rules.
		return map[string]any{"can_write": r.CanWrite, "tenant_id": r.TenantID, "knowledge_base_id": r.KnowledgeBaseID}, nil
	case "document", "put_annotations":
		snap, err := m.Snapshot(ctx, scope)
		if err != nil {
			return nil, errDatabase
		}
		if snap.Current.State == "" {
			return nil, errNotFound
		}
		evaluation := "unchanged"
		if r.Action == "put_annotations" {
			if err = c.PutManagementAnnotations(ctx, scope, r.Annotations, r.ExpectedRevision, time.Now().UTC()); err != nil {
				return nil, err
			}
			evaluation = "evaluated"
			if err = m.Reevaluate(ctx, scope); err != nil {
				evaluation = "pending"
			}
			snap, err = m.Snapshot(ctx, scope)
			if err != nil {
				return nil, errDatabase
			}
		}
		events, truncated, err := lifecycle.NewStore(s.db).RecentEvents(ctx, scope)
		if err != nil {
			return nil, errDatabase
		}
		docs := []document{{
			DocumentID: scope.DocumentID, State: string(snap.EffectiveState), LastEventID: snap.Current.LastEventID,
			Annotations: snap.Annotations, lifecycleVerified: true,
		}}
		if err := s.enrichDocumentFamilies(ctx, r, docs); err != nil {
			return nil, errDatabase
		}
		view := docs[0].governanceView(r, false)
		if synced, ok, e := outbox.NewStore(s.db).LastSyncedAt(ctx, outbox.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}, scope.DocumentID); e == nil && ok {
			view.LastSyncedAt = &synced
		}
		snap.Dependencies = readableAssessment(snap.Dependencies, s.readableKnowledgeBases(r))
		return map[string]any{"snapshot": snap, "events": events, "events_truncated": truncated, "evaluation_status": evaluation, "business_family": docs[0].BusinessFamily, "governance": view, "can_write": r.CanWrite}, nil
	case "rules", "put_rules":
		if r.Action == "put_rules" {
			if err := c.PutRules(ctx, lifecycle.PolicyScope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}, r.Rules, r.ExpectedRevision); err != nil {
				return nil, err
			}
		}
		return s.rules(ctx, r)
	case "governance_health":
		return s.governanceHealth(ctx, r)
	case "retry_blocked":
		count, err := outbox.NewStore(s.db).RetryBlocked(ctx, outbox.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}, time.Now().UTC())
		if err != nil {
			return nil, errDatabase
		}
		return map[string]any{"retried": count}, nil
	case "reviews":
		alerts, err := review.NewService(s.db, time.Now).List(ctx, outbox.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}, 1000)
		if err != nil {
			return nil, errDatabase
		}
		if s.titles != nil && len(alerts) > 0 {
			ids := make([]string, len(alerts))
			for i := range alerts {
				ids[i] = alerts[i].DocumentID
			}
			if titles, titleErr := s.titles(ctx, r.KnowledgeBaseID, ids); titleErr == nil {
				for i := range alerts {
					alerts[i].Title = titles[alerts[i].DocumentID]
				}
			}
		}
		return map[string]any{"alerts": alerts, "truncated": len(alerts) == 1000}, nil
	default:
		return nil, errors.New("invalid action")
	}
}
