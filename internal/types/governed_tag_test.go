package types

import "testing"

func TestProtectNativeTagsUsesExplicitDirectoryScope(t *testing.T) {
	t.Setenv("AGENTRAG_NATIVE_TAG_GOVERNANCE", "1")
	t.Setenv("AGENTRAG_TENANT_ID", "7")
	t.Setenv("AGENTRAG_KB_IDS", "selected,other,faq")
	t.Setenv("AGENTRAG_NATIVE_TAG_KB_IDS", "selected")
	if !ProtectNativeTags(7, "selected") || ProtectNativeTags(7, "other") ||
		ProtectNativeTags(7, "faq") || ProtectNativeTags(8, "selected") {
		t.Fatal("tag protection escaped the explicit scope")
	}
	t.Setenv("AGENTRAG_NATIVE_TAG_KB_IDS", "[]")
	if ProtectNativeTags(7, "selected") {
		t.Fatal("explicit empty scope fell back to the attachment scope")
	}
}
