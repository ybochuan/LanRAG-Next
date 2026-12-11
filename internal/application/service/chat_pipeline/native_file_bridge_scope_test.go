package chatpipeline

import (
	"context"
	"github.com/Tencent/WeKnora/internal/types"
	"reflect"
	"testing"
)

func TestNativeFileOnlyBridgeRetainsExactlyResolvedSelectedFiles(t *testing.T) {
	for _, tc := range []struct {
		name             string
		targets          types.SearchTargets
		raw              []string
		wantKB, wantDocs []string
		fail             bool
	}{
		{"file", types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "A", KnowledgeIDs: []string{"doc-a"}}}, []string{"doc-a"}, []string{"A"}, []string{"doc-a"}, false},
		{"multiple explicit files", types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "B", KnowledgeIDs: []string{"b", "unselected"}}, {Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "A", KnowledgeIDs: []string{"a"}}}, []string{"b", "a", "raw-unresolved", "b"}, []string{"B", "A"}, []string{"b", "a"}, false},
		{"none authorized", types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, TenantID: 7, KnowledgeBaseID: "A", KnowledgeIDs: []string{"a"}}}, []string{"unknown"}, nil, nil, true},
		{"unresolved whole must not expand", types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, TenantID: 7, KnowledgeBaseID: "A"}}, []string{"a"}, nil, nil, true},
		{"other tenant", types.SearchTargets{{Type: types.SearchTargetTypeKnowledge, TenantID: 9, KnowledgeBaseID: "A", KnowledgeIDs: []string{"a"}}}, []string{"a"}, nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cm := &types.ChatManage{}
			cm.SearchTargets = tc.targets
			cm.KnowledgeIDs = tc.raw
			cm.TenantID = 7
			kb, docs, err := (&PluginSearchParallel{}).bridgeRetrievalScope(context.Background(), cm)
			if (err != nil) != tc.fail || !reflect.DeepEqual(kb, tc.wantKB) || !reflect.DeepEqual(docs, tc.wantDocs) {
				t.Fatalf("got %v/%v %v", kb, docs, err)
			}
		})
	}
}
