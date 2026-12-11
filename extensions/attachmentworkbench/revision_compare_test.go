package attachmentworkbench

import "testing"

func TestRevisionAttachmentClassification(t *testing.T) {
	old := []revisionFile{
		{Name: "renamed.pdf", Digest: "same"},
		{Name: "Form.DOCX", Digest: "old"},
		{Name: "missing.pdf", Digest: "gone"},
	}
	next := []revisionFile{
		{Name: "same bytes.pdf", Digest: "same"},
		{Name: "form.docx", Digest: "new"},
		{Name: "brand new.pdf", Digest: "added"},
	}
	for _, tt := range []struct {
		name     string
		complete bool
		want     []string
	}{
		{"complete", true, []string{"retained", "replacement_candidate", "review_removed", "added"}},
		{"incomplete", false, []string{"retained", "replacement_candidate", "unverified", "unverified"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := compareRevisionFiles(old, next, tt.complete)
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v", got)
			}
			for i, w := range tt.want {
				if got[i].Status != w {
					t.Fatalf("row %d: got %+v, want %s", i, got[i], w)
				}
			}
		})
	}
}

func TestRevisionAttachmentDuplicateNamesAreNotAssumedToBeReplacements(t *testing.T) {
	old := []revisionFile{{Name: "form.pdf", Digest: "a"}, {Name: "FORM.pdf", Digest: "b"}}
	next := []revisionFile{{Name: "form.pdf", Digest: "c"}}
	for _, r := range compareRevisionFiles(old, next, true) {
		if r.Status != "unverified" {
			t.Fatalf("ambiguous name should require verification: %+v", r)
		}
	}
}

func TestRevisionAttachmentImplicitAnnexFilenameIsNotIdentity(t *testing.T) {
	old := []revisionFile{{Name: "annex-01.docx", Digest: "a"}}
	next := []revisionFile{{Name: "annex-01.docx", Digest: "b"}}
	for _, row := range compareRevisionFiles(old, next, true) {
		if row.Status != "unverified" {
			t.Fatalf("generated name is positional: %+v", row)
		}
	}
}
