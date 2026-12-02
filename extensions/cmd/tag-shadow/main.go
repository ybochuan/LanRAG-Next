// tag-shadow reads offline SQLite snapshots to diagnose native tag projections.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
)

type request struct {
	TenantID        uint64   `json:"tenant_id"`
	KnowledgeBaseID string   `json:"knowledge_base_id"`
	TagID           string   `json:"tag_id"`
	Documents       []string `json:"authorized_document_ids"`
}

func snapshotURI(path string) (string, error) {
	if path == "" {
		return "", errors.New("provide a checkpointed SQLite snapshot file")
	}
	name, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return "", errors.New("expected a nonempty file")
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := os.Stat(name + suffix)
		switch {
		case err == nil:
			if info.Size() > 0 {
				return "", errors.New("snapshot has a nonempty SQLite sidecar; checkpoint an offline copy first")
			}
		case !errors.Is(err, os.ErrNotExist):
			return "", err
		}
	}
	uriPath := filepath.ToSlash(name)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro&immutable=1&_pragma=query_only(ON)"}
	return uri.String(), nil
}

func openSnapshot(path string) (*sql.DB, error) {
	uri, err := snapshotURI(path)
	if err != nil {
		return nil, err
	}
	return sql.Open("sqlite", uri)
}

func readScope(scopePath string) (request, error) {
	var req request
	file, err := os.Open(scopePath)
	if err != nil {
		return req, err
	}
	defer file.Close()
	const maxScopeBytes = 1 << 20
	body := &io.LimitedReader{R: file, N: maxScopeBytes + 1}
	d := json.NewDecoder(body)
	d.DisallowUnknownFields()
	if err := d.Decode(&req); err != nil {
		return req, err
	}
	if err := d.Decode(new(any)); err != io.EOF || body.N == 0 {
		return req, errors.New("scope file must contain exactly one JSON object within 1 MiB")
	}
	return req, nil
}

func compare(ctx context.Context, nativePath, extensionPath, scopePath string, reconcile bool) (any, error) {
	req, err := readScope(scopePath)
	if err != nil {
		return nil, err
	}
	if reconcile && req.TagID != "" {
		return nil, errors.New("tag_id is only used for historical tag comparison")
	}
	native, err := openSnapshot(nativePath)
	if err != nil {
		return nil, err
	}
	defer native.Close()
	tx, err := native.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	extTx := tx
	if extensionPath != "" || !reconcile {
		extension, err := openSnapshot(extensionPath)
		if err != nil {
			return nil, err
		}
		defer extension.Close()
		extTx, err = extension.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
		defer extTx.Rollback()
	}
	if reconcile {
		return taggov.ReconcileProjectionSnapshot(ctx, tx, extTx, req.TenantID, req.KnowledgeBaseID, req.Documents)
	}
	return taggov.CompareLegacyStateTag(ctx, tx, extTx, req.TenantID, req.KnowledgeBaseID, req.TagID, req.Documents)
}

func main() {
	native := flag.String("native", "", "checkpointed offline native SQLite snapshot")
	extension := flag.String("extension", "", "checkpointed offline extension SQLite snapshot")
	scope := flag.String("scope", "", "JSON scope with an explicit native-authorized document list")
	inventory := flag.Bool("inventory", false, "report scoped tag directory, mapping and consumer counts")
	reconcile := flag.Bool("reconcile", false, "compare state, family and relation projections with authorized document facts")
	tenant := flag.Uint64("tenant", 0, "inventory tenant")
	kb := flag.String("kb", "", "inventory knowledge base ID")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var result any
	var err error
	switch {
	case *inventory && *reconcile:
		err = errors.New("select only one of -inventory and -reconcile")
	case *inventory:
		result, err = readInventory(ctx, *native, *extension, *tenant, *kb)
	default:
		result, err = compare(ctx, *native, *extension, *scope, *reconcile)
	}
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tag-shadow:", err)
		os.Exit(1)
	}
}
