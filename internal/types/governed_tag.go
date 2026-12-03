package types

import (
	"context"
	"os"
	"strconv"
	"strings"
)

// NativeTagProtectionEnabled enables the paired Core/Host protocol for an
// explicitly selected Lite profile. It does not depend on Host availability.
func NativeTagProtectionEnabled() bool {
	return os.Getenv("AGENTRAG_NATIVE_TAG_GOVERNANCE") == "1"
}

// ProtectNativeTags limits the new behavior to the configured tenant and KBs.
func ProtectNativeTags(tenant uint64, kb string) bool {
	if !NativeTagProtectionEnabled() || tenant == 0 || kb == "" {
		return false
	}
	configured, err := strconv.ParseUint(os.Getenv("AGENTRAG_TENANT_ID"), 10, 64)
	if err != nil || configured != tenant {
		return false
	}
	kbs, explicit := os.LookupEnv("AGENTRAG_NATIVE_TAG_KB_IDS")
	if !explicit {
		kbs = os.Getenv("AGENTRAG_KB_IDS")
	}
	for _, id := range strings.Split(kbs, ",") {
		if strings.TrimSpace(id) == kb {
			return true
		}
	}
	return false
}

// IsNativeTagWriter identifies the configured machine principal, separately
// from the operation-specific credential checked at the internal route.
func IsNativeTagWriter(ctx context.Context) bool {
	scope, ok := TenantAPIKeyScopeFromContext(ctx)
	id, err := strconv.ParseUint(os.Getenv("AGENTRAG_NATIVE_TAG_WRITER_KEY_ID"), 10, 64)
	return ok && err == nil && id != 0 && scope.KeyID == id
}

// ReservedGovernanceTagName detects reserved names, including unverified legacy
// variants. This check protects a name and does not prove managed identity.
func ReservedGovernanceTagName(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "gov:")
}

// ManagedTagCategory returns the accepted write category for a canonical name.
func ManagedTagCategory(name string) string {
	if len(name) > 128 {
		return ""
	}
	_, suffix, ok := strings.Cut(name, "gov:")
	if !ok || !strings.HasPrefix(name, "gov:") {
		return ""
	}
	category, value, ok := strings.Cut(suffix, ":")
	if !ok || value == "" {
		return ""
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			return ""
		}
	}
	switch category {
	case "state":
		switch value {
		case "pending", "scheduled", "active", "stale", "archived", "superseded", "failed":
			return category
		}
	case "family", "relation":
		return category
	}
	return ""
}

// ManagedNativeTag binds a verified directory entry to its exact native ID.
type ManagedNativeTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GovernedTagUpdate replaces one verified category if the observed set still matches.
type GovernedTagUpdate struct {
	Category    string             `json:"category"`
	Directory   []ManagedNativeTag `json:"directory"`
	ExpectedIDs []string           `json:"expected_ids"`
	DesiredIDs  []string           `json:"desired_ids"`
	FactVersion string             `json:"fact_version"`
	OperationID string             `json:"operation_id"`
	AllowEmpty  bool               `json:"allow_empty"`
}
