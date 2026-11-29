// tag-shadow compares one historical lifecycle tag against offline SQLite snapshots.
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

func openSnapshot(path string) (*sql.DB, error) {
	if path == "" {
		return nil, errors.New("provide a checkpointed SQLite snapshot file")
	}
	name, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("expected a nonempty file")
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := os.Stat(name + suffix)
		switch {
		case err == nil:
			if info.Size() > 0 {
				return nil, errors.New("snapshot has a nonempty SQLite sidecar; checkpoint an offline copy first")
			}
		case !errors.Is(err, os.ErrNotExist):
			return nil, err
		}
	}
	uriPath := filepath.ToSlash(name)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro&immutable=1&_pragma=query_only(ON)"}
	return sql.Open("sqlite", uri.String())
}

func compare(ctx context.Context, nativePath, extensionPath, scopePath string) error {
	file, err := os.Open(scopePath)
	if err != nil {
		return err
	}
	defer file.Close()
	var req request
	d := json.NewDecoder(io.LimitReader(file, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&req); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("scope file must contain exactly one JSON object")
	}

	native, err := openSnapshot(nativePath)
	if err != nil {
		return err
	}
	defer native.Close()
	extension, err := openSnapshot(extensionPath)
	if err != nil {
		return err
	}
	defer extension.Close()
	tx, err := native.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	extTx, err := extension.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer extTx.Rollback()

	result, err := taggov.CompareLegacyStateTag(ctx, tx, extTx, req.TenantID, req.KnowledgeBaseID, req.TagID, req.Documents)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func main() {
	native := flag.String("native", "", "checkpointed offline native SQLite snapshot")
	extension := flag.String("extension", "", "checkpointed offline extension SQLite snapshot")
	scope := flag.String("scope", "", "JSON scope with an explicit native-authorized document list")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := compare(ctx, *native, *extension, *scope); err != nil {
		fmt.Fprintln(os.Stderr, "tag-shadow:", err)
		os.Exit(1)
	}
}
