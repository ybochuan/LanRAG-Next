package lifecycle

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func TestEffectiveRuleLookupUsesIndexOrder(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	var plans []string
	err := db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "EXPLAIN QUERY PLAN "+selectEffectiveRulesSQL, "7", "kb-a")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a, b, c int
			var detail string
			if err := rows.Scan(&a, &b, &c, &detail); err != nil {
				return err
			}
			plans = append(plans, detail)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) == 0 || strings.Contains(strings.ToUpper(strings.Join(plans, " ")), "TEMP B-TREE") {
		t.Fatalf("rule lookup should use key order without temporary sorting: %v", plans)
	}
}

func TestEffectiveRuleReadStaysWithinWALSnapshot(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(t.TempDir(), "rules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := NewConfiguration(db)
	scope := PolicyScope{TenantID: 7, KnowledgeBaseID: "kb-a"}
	if err := cfg.PutRules(ctx, PolicyScope{TenantID: 7}, Rules{ValidDays: 17}, 0); err != nil {
		t.Fatal(err)
	}
	var before ResolvedRules
	if err := db.View(ctx, func(tx *sql.Tx) error {
		p, err := resolveRulesTx(ctx, tx, scope)
		if err != nil {
			return err
		}
		before = p
		if p.Source.KnowledgeBaseID != "" || p.Rules.ValidDays != 17 {
			t.Fatalf("expected existing tenant policy: %+v", p)
		}
		if err := cfg.PutRules(ctx, scope, Rules{ValidDays: 42}, 0); err != nil {
			return err
		}
		after, err := resolveRulesTx(ctx, tx, scope)
		if err != nil {
			return err
		}
		if after.Token != before.Token || after.Rules.ValidDays != 17 {
			t.Fatalf("single snapshot mixed policies: %+v / %+v", before, after)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p, local, err := cfg.ResolveForEdit(ctx, scope)
	if err != nil || p.Source != scope || p.Rules.ValidDays != 42 || local != 1 || p.Token == before.Token {
		t.Fatalf("next transaction must see scoped override: %+v %d %v", p, local, err)
	}
}

func BenchmarkEffectiveRuleLookup(b *testing.B) {
	ctx := b.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(b.TempDir(), "rules.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	cfg := NewConfiguration(db)
	for _, key := range []string{"", "kb-a"} {
		if err := cfg.PutRules(ctx, PolicyScope{TenantID: 7, KnowledgeBaseID: key}, Rules{ValidDays: 30}, 0); err != nil {
			b.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, key string }{{"override", "kb-a"}, {"inherit", "kb-b"}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := cfg.Resolve(ctx, PolicyScope{TenantID: 7, KnowledgeBaseID: tc.key}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
