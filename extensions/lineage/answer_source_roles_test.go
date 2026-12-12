package lineage

import (
	"context"
	"database/sql"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

func TestAnswerSourceRoleRenditionNeedsExactInputAndArtifact(t *testing.T) {
	reg, db, _, id, source := renditionFixture(t)
	ctx := t.Context()
	service := NewRenditions(reg, func(context.Context, string) (string, error) { return source, nil })
	b, err := service.Bind(ctx, fixtureScope, "doc", id)
	if err != nil {
		t.Fatal(err)
	}
	check := func(version string, ok bool) {
		t.Helper()
		if err := db.View(ctx, func(tx *sql.Tx) error {
			list, e := provenance.AnswerSourceRolesTx(ctx, tx, fixtureScope, "doc", version)
			if e != nil {
				return e
			}
			if ok {
				if len(list) != 1 || list[0].Kind != "rendition_of" || list[0].Status != "binding_only" {
					t.Errorf("unexpected binding %v", list)
				}
			} else if len(list) != 0 {
				t.Errorf("stale receipt %v", list)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(b.VersionID, true)
	check("other-version", false)
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE ext_parser_artifacts SET middle_json='{"schema_version":"2.0","pages":[1]}' WHERE identity_key=?`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check(b.VersionID, false)
}
