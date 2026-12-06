package taggov

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type attachmentFixture struct {
	key         string
	attachment  string
	otherName   string
	otherID     string
	mu          sync.Mutex
	applied     bool
	verified    bool
	ensures     int
	updates     int
	lastDesired []string
}

// newAttachmentFixture serves the native classified routes for one document
// that already carries an ordinary tag and one unrelated family tag.
func newAttachmentFixture(t *testing.T) (*ManagedStore, *attachmentFixture) {
	t.Helper()
	ctx := t.Context()
	scope := Scope{7, "kb-a", "doc-a"}
	state := &attachmentFixture{
		key:        strings.Repeat("k", 32),
		attachment: managedTagID(scope, AttachmentTagName),
		otherName:  familyNamespace + "other",
		otherID:    managedTagID(scope, familyNamespace+"other"),
		verified:   true,
	}
	native := func(id, name string) map[string]any {
		return map[string]any{"id": id, "name": name, "tenant_id": 7, "knowledge_base_id": "kb-a"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data}) }
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/knowledge-bases/kb-a/tags/governance/ensure":
			state.ensures++
			if r.Header.Get("X-AgentRAG-Native-Tag-Key") != state.key || r.Header.Get("X-AgentRAG-Bridge-Version") != "1" {
				t.Error("missing operation credential or version")
			}
			send(native(state.attachment, AttachmentTagName))
		case "GET /api/v1/knowledge/doc-a/tags/ids":
			tags := []any{native("ordinary-a", "ordinary"), native(state.otherID, state.otherName)}
			if state.applied {
				tags = append(tags, native(state.attachment, AttachmentTagName))
			}
			send(map[string]any{"knowledge_id": "doc-a", "tenant_id": 7, "knowledge_base_id": "kb-a", "tags_verified": state.verified, "tags": tags})
		case "PUT /api/v1/knowledge-bases/kb-a/tags/governance/documents/doc-a":
			state.updates++
			var body struct {
				Category  string            `json:"category"`
				Directory []managedTagEntry `json:"directory"`
				Expected  []string          `json:"expected_ids"`
				Desired   []string          `json:"desired_ids"`
				Operation string            `json:"operation_id"`
				Fact      string            `json:"fact_version"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("classified request: %v", err)
			}
			if body.Category != "family" || body.Operation != "attachment-import:doc-a" || body.Fact != "attachment:doc-a" {
				t.Errorf("classified request: %+v", body)
			}
			if len(body.Directory) != 2 || !sameIDs(body.Expected, []string{state.otherID}) || !sameIDs(body.Desired, []string{state.attachment, state.otherID}) {
				t.Errorf("classified ids: directory=%+v expected=%v desired=%v", body.Directory, body.Expected, body.Desired)
			}
			state.lastDesired = body.Desired
			state.applied = true
			send(map[string]any{"tag_ids": body.Desired})
		default:
			t.Errorf("unexpected native request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client, err := weknora.NewClient(server.URL, "api-key", 7)
	if err != nil {
		t.Fatal(err)
	}
	db := tagDatabase(t)
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a',?,?,1)`, state.otherName, state.otherID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return NewManagedStore(NewHTTPStore(client), db, state.key), state
}

func TestTagAttachmentWritesGovernedFamilyTag(t *testing.T) {
	managed, state := newAttachmentFixture(t)
	if err := managed.TagAttachment(t.Context(), 7, "kb-a", "doc-a", "attachment-import:doc-a"); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.ensures != 1 || state.updates != 1 {
		t.Fatalf("ensure calls=%d, classified writes=%d", state.ensures, state.updates)
	}
	if !sameIDs(state.lastDesired, []string{state.attachment, state.otherID}) {
		t.Fatalf("unrelated family tag was not preserved: %v", state.lastDesired)
	}
}

func TestTagAttachmentIsIdempotent(t *testing.T) {
	managed, state := newAttachmentFixture(t)
	state.mu.Lock()
	state.applied = true
	state.mu.Unlock()
	if err := managed.TagAttachment(t.Context(), 7, "kb-a", "doc-a", "attachment-import:doc-a"); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.updates != 0 {
		t.Fatalf("an already tagged attachment was rewritten %d times", state.updates)
	}
}

func TestTagAttachmentFailsClosedOnUnverifiedTags(t *testing.T) {
	managed, state := newAttachmentFixture(t)
	state.mu.Lock()
	state.verified = false
	state.mu.Unlock()
	err := managed.TagAttachment(t.Context(), 7, "kb-a", "doc-a", "attachment-import:doc-a")
	if !errors.Is(err, ErrAmbiguousTags) {
		t.Fatalf("unverified tag set must refuse the classified write: %v", err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.updates != 0 {
		t.Fatalf("unverified tag set still wrote %d times", state.updates)
	}
}

func TestTagAttachmentRejectsEmptyOperation(t *testing.T) {
	managed, state := newAttachmentFixture(t)
	if err := managed.TagAttachment(t.Context(), 7, "kb-a", "doc-a", ""); err == nil {
		t.Fatal("an empty operation identifier must be rejected")
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.ensures != 0 || state.updates != 0 {
		t.Fatalf("invalid request reached native Core: ensures=%d writes=%d", state.ensures, state.updates)
	}
}

func TestEnsureAttachmentTagCreatesCatalogEntry(t *testing.T) {
	managed, state := newAttachmentFixture(t)
	if err := managed.EnsureAttachmentTag(t.Context(), 7, "kb-a"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := managed.db.View(t.Context(), func(tx *sql.Tx) error {
		return tx.QueryRowContext(t.Context(), `SELECT tag_id FROM ext_kb_tag_mapping WHERE tenant_id='7' AND knowledge_base_id='kb-a' AND canonical_name=?`, AttachmentTagName).Scan(&id)
	}); err != nil {
		t.Fatal(err)
	}
	if id != state.attachment {
		t.Fatalf("catalog entry %q does not match the deterministic id %q", id, state.attachment)
	}
}
