package lineage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// VerifySliceDocument performs only native GETs and local read transactions.
// Unlike Refresh, it cannot register or advance an observed version.
func (v *ComponentVerifier) VerifySliceDocument(ctx context.Context, s provenance.Scope, doc string, fields []provenance.InputEvidence) (provenance.SourceRef, error) {
	var no provenance.SourceRef
	if v == nil || v.registry == nil || v.reader == nil || v.reader.client == nil || s.TenantID != v.reader.client.TenantID() || !v.reader.scopes[s.KnowledgeBaseID] || !validID(doc) {
		return no, ErrEvidence
	}
	chunks := map[string]bool{}
	for _, f := range fields {
		if f.DocumentID != doc || !validHash(f.ValueHash) {
			return no, ErrEvidence
		}
		if f.ChunkID != "" {
			if !validID(f.ChunkID) || strings.Contains(f.ChunkID, ",") {
				return no, ErrEvidence
			}
			chunks[f.ChunkID] = true
		}
	}
	readyText := len(chunks) > 0
	var snapshot Snapshot
	if len(chunks) == 0 {
		if len(fields) > 0 {
			return no, ErrEvidence
		}
		var err error
		snapshot, err = v.reader.Capture(ctx, s, doc)
		if err != nil {
			return no, err
		}
	} else {
		ids := make([]string, 0, len(chunks))
		for id := range chunks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := v.reader.client.JSON(ctx, http.MethodGet, "/api/v1/knowledge-bases/"+url.PathEscape(s.KnowledgeBaseID)+"/knowledge/"+url.PathEscape(doc)+"/source-snapshot", url.Values{"view": {"components-v1"}, "chunk_ids": {strings.Join(ids, ",")}}, nil, &env); err != nil {
			var upstream *weknora.UpstreamError
			if errors.As(err, &upstream) && (upstream.Status == http.StatusForbidden || upstream.Status == http.StatusNotFound || upstream.Status == http.StatusUnauthorized) {
				return no, ErrEvidence
			}
			return no, provenance.ErrUnavailable
		}
		if len(env.Data) > 2<<20 {
			return no, ErrEvidence
		}
		var c Components
		dec := json.NewDecoder(bytes.NewReader(env.Data))
		dec.DisallowUnknownFields()
		if dec.Decode(&c) != nil || dec.Decode(new(any)) != io.EOF || c.View != "components-v1" || len(c.ChunkFields) != len(chunks) || c.Snapshot.Validate(s, doc) != nil {
			return no, ErrEvidence
		}
		snapshot = c.Snapshot
		leaves := map[string]string{}
		for _, leaf := range snapshot.Chunks {
			leaves[leaf.ID] = leaf.FieldsHash
		}
		for _, id := range ids {
			fs := c.ChunkFields[id]
			if fs["is_enabled"] != sha([]byte("true")) || fs["index_status"] != sha([]byte(`""`)) && fs["index_status"] != sha([]byte(`"ready"`)) || len(fs) != len(chunkFieldNames) || leaves[id] != headerDigest(fs) {
				return no, ErrEvidence
			}
			if fs["index_status"] != sha([]byte(`"ready"`)) || fs["chunk_type"] != sha([]byte(`"text"`)) {
				readyText = false
			}
			for _, field := range chunkFieldNames {
				if !validHash(fs[field]) {
					return no, ErrEvidence
				}
			}
		}
		for _, f := range fields {
			var actual string
			if f.ChunkID == "" {
				actual = snapshot.HeaderFields[f.Field]
			} else {
				actual = c.ChunkFields[f.ChunkID][f.Field]
			}
			if actual != f.ValueHash {
				return no, ErrEvidence
			}
		}
	}
	if snapshot.HeaderFields["enable_status"] != sha([]byte(`"enabled"`)) || snapshot.HeaderFields["parse_status"] != sha([]byte(`"completed"`)) {
		return no, ErrEvidence
	}
	var ref provenance.SourceRef
	err := v.registry.db.View(ctx, func(tx *sql.Tx) error {
		current, e := currentVersion(ctx, tx, s, doc)
		if errors.Is(e, sql.ErrNoRows) {
			// Missing JOIN rows may also mean broken lineage. Pass verified native
			// facts only; the final Host transaction distinguishes those cases.
			h := snapshot.HeaderFields
			empty := h["metadata"] == sha([]byte("null")) || h["metadata"] == sha([]byte(`""`)) || h["metadata"] == sha([]byte(`"e30="`))
			return &provenance.UnregisteredSliceSource{FileHashDigest: h["file_hash"], ChannelDigest: h["channel"], TitleDigest: h["title"], ReadyText: readyText,
				PlainUpload: empty && (h["channel"] == sha([]byte(`"web"`)) || h["channel"] == sha([]byte(`""`)))}
		}
		if e != nil || current.RootHash != snapshot.RootHash {
			return ErrEvidence
		}
		ref = provenance.SourceRef{DocumentID: doc, VersionID: current.ID}
		return nil
	})
	return ref, err
}

// SliceAttachmentDocuments reads only requested, previously native-authorized metadata.
func (v *ComponentVerifier) SliceAttachmentDocuments(ctx context.Context, s provenance.Scope, ids []string) ([]provenance.NativeAttachmentIdentity, error) {
	if v == nil || v.reader == nil || !v.reader.scopes[s.KnowledgeBaseID] || v.reader.client == nil || s.TenantID != v.reader.client.TenantID() || len(ids) == 0 || len(ids) > 32 {
		return nil, provenance.ErrEvidence
	}
	docs, e := v.reader.client.AttachmentDocuments(ctx, []string{s.KnowledgeBaseID}, ids)
	if e != nil {
		return nil, provenance.ErrUnavailable
	}
	out := make([]provenance.NativeAttachmentIdentity, 0, len(docs))
	for _, d := range docs {
		out = append(out, provenance.NativeAttachmentIdentity{ID: d.ID, KnowledgeBaseID: d.KnowledgeBaseID, Channel: d.Channel, Title: d.Title, FileHash: d.FileHash, ParentDocumentID: d.ParentDocumentID, ImportID: d.ImportID, ExtractedSHA256: d.ExtractedSHA256, TenantID: d.TenantID, IsAttachment: d.IsAttachment, ParseStatus: d.ParseStatus, EnableStatus: d.EnableStatus})
	}
	return out, nil
}
