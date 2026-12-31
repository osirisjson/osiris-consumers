// Tests for the tenant and subscription catalog reader: best-effort
// decoding, no invented values, and the provider.account subscription
// field with its provider.subscription fallback.
package azure

import (
	"encoding/json"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
)

func TestDecodeCatalogIsBestEffort(t *testing.T) {
	for name, md := range map[string]document.Metadata{
		"absent":    {},
		"malformed": {Extra: map[string]json.RawMessage{catalogMetadataKey: json.RawMessage(`{"subscriptions":[1,2]}`)}},
		"null":      {Extra: map[string]json.RawMessage{catalogMetadataKey: json.RawMessage(`null`)}},
	} {
		c := decodeCatalog(md)
		if _, ok := c.subscriptionName("any"); ok {
			t.Errorf("%s: an empty catalog must name nothing", name)
		}
		if len(c.exportedTenants()) != 0 {
			t.Errorf("%s: an empty catalog has no exported tenant", name)
		}
	}
}

func TestCatalogLookupsNeverInvent(t *testing.T) {
	md := document.Metadata{Extra: map[string]json.RawMessage{catalogMetadataKey: json.RawMessage(`{
		"tenants": {"t1": {"tenant_id": "t1", "name": "InGen"}, "t2": {"tenant_id": "t2"}},
		"subscriptions": {
			"s1": {"coverage": "exported", "name": "FACTORY-00-sub", "tenant_id": "t1"},
			"s2": {"coverage": "reference_only"}
		}}`)}}
	c := decodeCatalog(md)
	if name, ok := c.subscriptionName("s1"); !ok || name != "FACTORY-00-sub" {
		t.Errorf("subscriptionName(s1) = (%q, %v)", name, ok)
	}
	if _, ok := c.subscriptionName("s2"); ok {
		t.Errorf("a coverage-only entry has no name")
	}
	if _, ok := c.subscriptionTenant("s2"); ok {
		t.Errorf("a coverage-only entry has no tenant")
	}
	if _, ok := c.tenantName("t2"); ok {
		t.Errorf("an unnamed tenant must stay unnamed")
	}
	if got := c.exportedTenants(); len(got) != 1 || got[0] != "t1" {
		t.Errorf("exportedTenants = %v, want [t1]", got)
	}
}

func TestSubscriptionOfPrefersAccount(t *testing.T) {
	if got := subscriptionOf(document.Provider{Account: "a", Subscription: "s"}); got != "a" {
		t.Errorf("subscriptionOf = %q, want provider.account", got)
	}
	if got := subscriptionOf(document.Provider{Subscription: "s"}); got != "s" {
		t.Errorf("subscriptionOf = %q, want the provider.subscription fallback", got)
	}
}
