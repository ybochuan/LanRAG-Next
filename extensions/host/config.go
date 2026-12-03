// Package host owns Extension Host configuration and component lifetimes.
package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/parser"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// Config enables background side effects only in explicit worker mode. APIKey
// must never be logged; formatting and JSON serialization redact the credential.
type Config struct {
	ManagementKey         string   `json:"-"`
	CorrectionSourcesKey  string   `json:"-"`
	BeforeGenerateKey     string   `json:"-"`
	IngestEventKey        string   `json:"-"`
	NativeTagWriteKey     string   `json:"-"`
	NativeTagKBIDs        []string // Nil in existing paired deployments uses the explicit worker scope.
	NativeTagWritesPaused bool
	Parser                *parser.NativeConfig          `json:"-"` // Optional authenticated native PDF route.
	FamilyEmbedder        *business.LocalFamilyEmbedder `json:"-"`
	Mode                  string
	SharedDB              bool
	DBPath                string
	CorrectionDir         string   // Managed correction Markdown directory, defaults beside DBPath.
	CorrectionKBIDs       []string // Nil enables evidence in all configured KBs.
	NativeDBPath          string
	UpstreamURL           string
	APIKey                string `json:"-"`
	TenantID              uint64
	KnowledgeBaseIDs      []string
	ReconcileInterval     time.Duration
	PollInterval          time.Duration
	Lease                 time.Duration
	RetryDelay            time.Duration
	MaxAttempts           int
	ShutdownTimeout       time.Duration
	CleanupRetention      time.Duration
	CleanupInterval       time.Duration
	CleanupAuto           bool
	EvidenceRetention     time.Duration
	EvidenceInterval      time.Duration
}

// String deliberately excludes configuration values, including KB metadata.
func (Config) String() string { return "AgentRAG host configuration (redacted)" }

// GoString also protects %#v formatting.
func (c Config) GoString() string { return c.String() }

// LoadConfig reads process environment through the supplied function; it does
// not read .env files, create a database or contact the upstream API.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{Mode: "probe", ReconcileInterval: time.Minute, PollInterval: time.Second, Lease: time.Minute, RetryDelay: 5 * time.Second, MaxAttempts: 5, ShutdownTimeout: 10 * time.Second, CleanupRetention: 30 * 24 * time.Hour, CleanupInterval: time.Hour, EvidenceRetention: 30 * 24 * time.Hour, EvidenceInterval: 24 * time.Hour}
	if getenv == nil {
		return c, errors.New("environment reader required")
	}
	c.ManagementKey = getenv("AGENTRAG_MANAGEMENT_KEY")
	c.CorrectionSourcesKey = getenv("AGENTRAG_CORRECTION_SOURCES_KEY")
	c.BeforeGenerateKey = getenv("AGENTRAG_BEFORE_GENERATE_KEY")
	c.IngestEventKey = getenv("AGENTRAG_INGEST_EVENT_KEY")
	if getenv("AGENTRAG_NATIVE_TAG_GOVERNANCE") == "1" {
		c.NativeTagWriteKey = getenv("AGENTRAG_NATIVE_TAG_WRITE_KEY")
		if len(c.NativeTagWriteKey) < 32 || strings.TrimSpace(getenv("DB_DRIVER")) != "sqlite" {
			return c, errors.New("native tag governance requires SQLite and a dedicated write credential")
		}
		c.NativeTagWritesPaused = getenv("AGENTRAG_NATIVE_TAG_WRITES_PAUSED") == "1"
		if raw := strings.TrimSpace(getenv("AGENTRAG_NATIVE_TAG_KB_IDS")); raw != "" {
			c.NativeTagKBIDs = []string{}
			if raw != "[]" {
				for _, id := range strings.Split(raw, ",") {
					c.NativeTagKBIDs = append(c.NativeTagKBIDs, strings.TrimSpace(id))
				}
			}
		}
	}
	embedder, err := business.LoadFamilyEmbedder(getenv)
	if err != nil {
		return c, err
	}
	c.FamilyEmbedder = embedder
	if mode := getenv("AGENTRAG_MODE"); mode != "" {
		c.Mode = strings.TrimSpace(mode)
	}
	parserKeys := []string{"AGENTRAG_PARSER_UPSTREAM_URL", "AGENTRAG_PARSER_UPSTREAM_KEY", "AGENTRAG_PARSER_PROXY_KEY", "AGENTRAG_PARSER_ARTIFACT_ROOT", "AGENTRAG_PARSER_SCOPES", "AGENTRAG_PARSER_BULK_TIMEOUT"}
	parserEnabled := false
	for _, key := range parserKeys {
		parserEnabled = parserEnabled || getenv(key) != ""
	}
	if parserEnabled {
		p := &parser.NativeConfig{UpstreamURL: getenv(parserKeys[0]), UpstreamKey: getenv(parserKeys[1]), APIKey: getenv(parserKeys[2]), ArtifactRoot: getenv(parserKeys[3])}
		if raw := getenv(parserKeys[5]); raw != "" {
			var err error
			p.BulkTimeout, err = time.ParseDuration(raw)
			if err != nil || p.BulkTimeout <= 0 {
				return c, errors.New("invalid AGENTRAG_PARSER_BULK_TIMEOUT")
			}
		}
		decoder := json.NewDecoder(strings.NewReader(getenv(parserKeys[4])))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&p.Scopes); err != nil || decoder.Decode(new(any)) != io.EOF {
			return c, errors.New("invalid AGENTRAG_PARSER_SCOPES")
		}
		c.Parser = p
	}
	workerKeys := []string{"AGENTRAG_DB_MODE", "AGENTRAG_EXT_DB", "AGENTRAG_CORRECTION_DIR", "AGENTRAG_CORRECTION_KB_IDS", "AGENTRAG_WEKNORA_URL", "AGENTRAG_WEKNORA_API_KEY", "AGENTRAG_TENANT_ID", "AGENTRAG_KB_IDS", "AGENTRAG_RECONCILE_INTERVAL", "AGENTRAG_OUTBOX_POLL_INTERVAL", "AGENTRAG_OUTBOX_LEASE", "AGENTRAG_OUTBOX_RETRY_DELAY", "AGENTRAG_OUTBOX_MAX_ATTEMPTS"}
	if c.Mode == "probe" {
		for _, key := range workerKeys {
			if getenv(key) != "" {
				return c, errors.New("worker options require AGENTRAG_MODE=worker")
			}
		}
	}
	c.CorrectionDir = strings.TrimSpace(getenv("AGENTRAG_CORRECTION_DIR"))
	c.DBPath, c.UpstreamURL, c.APIKey = getenv("AGENTRAG_EXT_DB"), getenv("AGENTRAG_WEKNORA_URL"), getenv("AGENTRAG_WEKNORA_API_KEY")
	if c.Mode == "worker" {
		driver := strings.TrimSpace(getenv("DB_DRIVER"))
		if driver == "" || driver == "sqlite" {
			c.NativeDBPath = strings.TrimSpace(getenv("DB_PATH"))
		}
		switch strings.TrimSpace(getenv("AGENTRAG_DB_MODE")) {
		case "", "separate":
		case "shared":
			if driver != "sqlite" || !filepath.IsAbs(c.NativeDBPath) || strings.TrimSpace(c.DBPath) != "" {
				return c, errors.New("shared mode requires DB_DRIVER=sqlite, an absolute DB_PATH and no AGENTRAG_EXT_DB")
			}
			c.SharedDB, c.DBPath = true, filepath.Clean(c.NativeDBPath)
			c.NativeDBPath = c.DBPath
		default:
			return c, errors.New("AGENTRAG_DB_MODE must be separate or shared")
		}
		if strings.TrimSpace(c.DBPath) == "" {
			c.DBPath = defaultDBPath()
		}
		if strings.HasPrefix(c.DBPath, "~/") || strings.HasPrefix(c.DBPath, `~\`) {
			home, err := os.UserHomeDir()
			if err != nil {
				return c, errors.New("cannot resolve extension database home directory")
			}
			c.DBPath = filepath.Join(home, c.DBPath[2:])
		}
		if c.DBPath != ":memory:" && !strings.HasPrefix(c.DBPath, "file:") {
			absolute, err := filepath.Abs(c.DBPath)
			if err != nil {
				return c, errors.New("cannot resolve extension database path")
			}
			c.DBPath = absolute
		}
	}
	if raw := getenv("AGENTRAG_TENANT_ID"); raw != "" {
		tenant, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return c, errors.New("invalid AGENTRAG_TENANT_ID")
		}
		c.TenantID = tenant
	}
	if raw := getenv("AGENTRAG_KB_IDS"); raw != "" {
		for _, id := range strings.Split(raw, ",") {
			c.KnowledgeBaseIDs = append(c.KnowledgeBaseIDs, strings.TrimSpace(id))
		}
	}
	if raw := strings.TrimSpace(getenv("AGENTRAG_CORRECTION_KB_IDS")); raw != "" {
		c.CorrectionKBIDs = []string{}
		if raw != "[]" {
			for _, id := range strings.Split(raw, ",") {
				c.CorrectionKBIDs = append(c.CorrectionKBIDs, strings.TrimSpace(id))
			}
		}
	}
	for _, setting := range []struct {
		name  string
		value *time.Duration
	}{
		{"AGENTRAG_RECONCILE_INTERVAL", &c.ReconcileInterval}, {"AGENTRAG_OUTBOX_POLL_INTERVAL", &c.PollInterval},
		{"AGENTRAG_OUTBOX_LEASE", &c.Lease}, {"AGENTRAG_OUTBOX_RETRY_DELAY", &c.RetryDelay}, {"AGENTRAG_SHUTDOWN_TIMEOUT", &c.ShutdownTimeout},
		{"AGENTRAG_CLEANUP_INTERVAL", &c.CleanupInterval}, {"AGENTRAG_EVIDENCE_RETENTION_INTERVAL", &c.EvidenceInterval},
	} {
		if raw := getenv(setting.name); raw != "" {
			duration, err := time.ParseDuration(raw)
			if err != nil {
				return c, fmt.Errorf("invalid %s", setting.name)
			}
			*setting.value = duration
		}
	}
	if raw := getenv("AGENTRAG_OUTBOX_MAX_ATTEMPTS"); raw != "" {
		attempts, err := strconv.Atoi(raw)
		if err != nil {
			return c, errors.New("invalid AGENTRAG_OUTBOX_MAX_ATTEMPTS")
		}
		c.MaxAttempts = attempts
	}
	if raw := getenv("AGENTRAG_CLEANUP_RETENTION_DAYS"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days < 1 || days > 3650 {
			return c, errors.New("invalid AGENTRAG_CLEANUP_RETENTION_DAYS")
		}
		c.CleanupRetention = time.Duration(days) * 24 * time.Hour
	}
	if raw := strings.ToLower(strings.TrimSpace(getenv("AGENTRAG_CLEANUP_AUTO"))); raw == "1" || raw == "true" {
		c.CleanupAuto = true
	}
	if raw := getenv("AGENTRAG_EVIDENCE_RETENTION_DAYS"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days < 1 || days > 3650 {
			return c, errors.New("invalid AGENTRAG_EVIDENCE_RETENTION_DAYS")
		}
		c.EvidenceRetention = time.Duration(days) * 24 * time.Hour
	}
	return c, c.Validate()
}

// defaultDBPath works from the repository root, extension module, or a package
// directory. An installed binary outside the checkout uses its working directory.
func defaultDBPath() string {
	cwd, _ := os.Getwd()
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(filepath.Join(dir, "extensions", "go.mod")); err == nil && info.Mode().IsRegular() {
			return filepath.Join(dir, "data", "agentrag_ext.db")
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return filepath.Join(cwd, "data", "agentrag_ext.db")
}

// Validate is also required for programmatically constructed configurations.
func (c Config) Validate() error {
	if k := c.NativeTagWriteKey; k != "" && (c.Mode != "worker" || c.NativeDBPath == "" || len(k) < 32 || strings.ContainsAny(k, "\r\n") ||
		k == c.APIKey || k == c.ManagementKey || k == c.CorrectionSourcesKey || k == c.BeforeGenerateKey || k == c.IngestEventKey ||
		(c.Parser != nil && (k == c.Parser.APIKey || k == c.Parser.UpstreamKey))) {
		return errors.New("native tag governance requires SQLite worker mode and a distinct write credential")
	}
	if c.NativeTagWriteKey != "" {
		u, err := url.Parse(c.UpstreamURL)
		if err != nil || !net.ParseIP(u.Hostname()).IsLoopback() {
			return errors.New("native tag governance requires a loopback IP origin")
		}
	}
	if k := c.IngestEventKey; k != "" && (c.Mode != "worker" || len(k) < 32 || k == c.APIKey || k == c.ManagementKey ||
		k == c.CorrectionSourcesKey || k == c.BeforeGenerateKey || (c.Parser != nil && (k == c.Parser.APIKey || k == c.Parser.UpstreamKey))) {
		return errors.New("ingest event hook requires worker mode and a distinct credential of at least 32 bytes")
	}
	if c.ManagementKey != "" && len(c.ManagementKey) < 32 {
		return errors.New("management credential must contain at least 32 bytes")
	}
	if c.CorrectionSourcesKey != "" || c.BeforeGenerateKey != "" {
		if len(c.ManagementKey) < 32 || len(c.CorrectionSourcesKey) < 32 || len(c.BeforeGenerateKey) < 32 ||
			c.CorrectionSourcesKey == c.BeforeGenerateKey || c.CorrectionSourcesKey == c.ManagementKey || c.BeforeGenerateKey == c.ManagementKey {
			return errors.New("correction-sources and before-generate require distinct credentials of at least 32 bytes, separate from management")
		}
	}
	if c.Parser != nil {
		if _, err := parser.NewNativeHandler(*c.Parser); err != nil {
			return errors.New("invalid native parser configuration")
		}
	}
	if c.Mode != "probe" && c.Mode != "worker" {
		return errors.New("AGENTRAG_MODE must be probe or worker")
	}
	for _, duration := range []time.Duration{c.ReconcileInterval, c.PollInterval, c.Lease, c.RetryDelay, c.ShutdownTimeout, c.CleanupInterval, c.EvidenceInterval} {
		if duration < time.Millisecond || duration > 24*time.Hour {
			return errors.New("host durations must be between 1ms and 24h")
		}
	}
	if c.CleanupRetention < 24*time.Hour || c.CleanupRetention > 3650*24*time.Hour {
		return errors.New("cleanup retention must be between 1 and 3650 days")
	}
	if c.MaxAttempts < 1 || c.MaxAttempts > 100 {
		return errors.New("outbox attempts must be 1..100")
	}
	if c.Mode == "probe" {
		if c.SharedDB || c.DBPath != "" || c.CorrectionDir != "" || c.CorrectionKBIDs != nil || c.UpstreamURL != "" || c.APIKey != "" || c.TenantID != 0 || len(c.KnowledgeBaseIDs) != 0 || c.FamilyEmbedder != nil {
			return errors.New("probe configuration contains worker options")
		}
		return nil
	}
	if strings.TrimSpace(c.DBPath) == "" || c.DBPath == ":memory:" || strings.HasPrefix(c.DBPath, "file:") {
		return errors.New("extension database filesystem path required")
	}
	if c.SharedDB && (!filepath.IsAbs(c.DBPath) || filepath.Clean(c.DBPath) != filepath.Clean(c.NativeDBPath)) {
		return errors.New("shared database and native path must be the same absolute path")
	}
	if _, err := weknora.NewClient(c.UpstreamURL, c.APIKey, c.TenantID); err != nil {
		return errors.New("invalid worker API origin, key or tenant")
	}
	if len(c.KnowledgeBaseIDs) < 1 || len(c.KnowledgeBaseIDs) > 1000 {
		return errors.New("worker requires 1..1000 knowledge bases")
	}
	seen := make(map[string]bool)
	for _, id := range c.KnowledgeBaseIDs {
		if !weknora.ValidID(id) || seen[id] {
			return errors.New("invalid or duplicate worker knowledge base")
		}
		seen[id] = true
	}
	tagKBs := make(map[string]bool, len(c.NativeTagKBIDs))
	for _, id := range c.NativeTagKBIDs {
		if !seen[id] || tagKBs[id] {
			return errors.New("invalid or duplicate AGENTRAG_NATIVE_TAG_KB_IDS member")
		}
		tagKBs[id] = true
	}
	for _, id := range c.CorrectionKBIDs {
		if !seen[id] {
			return errors.New("invalid or duplicate AGENTRAG_CORRECTION_KB_IDS member")
		}
		delete(seen, id)
	}
	return nil
}
