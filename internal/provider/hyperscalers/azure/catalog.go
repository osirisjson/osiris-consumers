// This file reads the OSIRIS JSON Producer for Microsoft Azure's tenant
// and subscription catalog, carried as the "osiris.azure" member of the
// document's "metadata" object: every tenant and subscription the
// snapshot references, each subscription with its coverage ("exported"
// for the subscription this document scopes, "reference_only" for one a
// resource only points at) and, when the OSIRIS JSON Producer could
// resolve them, its display name and tenant.
//
// The catalog is read best-effort and offline, from the document
// alone. A missing, malformed or partial catalog yields empty values,
// never an error and never an invented name: a subscription the
// catalog does not name keeps its raw identifier wherever it is shown.
// The catalog says nothing about management-group membership, so a
// foreign subscription is never placed inside the management-group
// tree on its strength.
package azure

import (
	"encoding/json"

	"go.osirisjson.org/consumers/internal/document"
)

// catalogMetadataKey is the "metadata" member the catalog lives under.
const catalogMetadataKey = "osiris.azure"

// Coverage values the catalog uses for a subscription.
const (
	coverageExported      = "exported"
	coverageReferenceOnly = "reference_only"
)

// azureCatalog is the decoded "metadata.osiris.azure" object. Both
// maps are keyed by the raw tenant or subscription identifier.
type azureCatalog struct {
	Tenants       map[string]catalogTenant       `json:"tenants"`
	Subscriptions map[string]catalogSubscription `json:"subscriptions"`
}

// catalogTenant is one catalog tenant entry. Name is empty when the
// OSIRIS JSON Producer did not resolve it.
type catalogTenant struct {
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
}

// catalogSubscription is one catalog subscription entry. Every field
// may be empty: an entry can carry only its coverage.
type catalogSubscription struct {
	Coverage string `json:"coverage"`
	Name     string `json:"name"`
	TenantID string `json:"tenant_id"`
}

// decodeCatalog decodes md's "osiris.azure" member best-effort. A
// document without one, or with one this package cannot decode,
// yields an empty catalog.
func decodeCatalog(md document.Metadata) azureCatalog {
	var c azureCatalog
	raw, ok := md.Extra[catalogMetadataKey]
	if !ok || len(raw) == 0 {
		return c
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return azureCatalog{}
	}
	return c
}

// subscriptionName returns the catalog's display name for subID, and
// whether it has one.
func (c azureCatalog) subscriptionName(subID string) (string, bool) {
	s, ok := c.Subscriptions[subID]
	if !ok || s.Name == "" {
		return "", false
	}
	return s.Name, true
}

// subscriptionTenant returns the tenant the catalog asserts for subID,
// and whether it asserts one.
func (c azureCatalog) subscriptionTenant(subID string) (string, bool) {
	s, ok := c.Subscriptions[subID]
	if !ok || s.TenantID == "" {
		return "", false
	}
	return s.TenantID, true
}

// exportedTenants returns the tenant of every subscription the catalog
// marks as exported, the subscriptions this document actually scopes.
func (c azureCatalog) exportedTenants() []string {
	var out []string
	for _, s := range c.Subscriptions {
		if s.Coverage == coverageExported && s.TenantID != "" {
			out = append(out, s.TenantID)
		}
	}
	return out
}

// tenantName returns the catalog's display name for tenantID, and
// whether it has one.
func (c azureCatalog) tenantName(tenantID string) (string, bool) {
	t, ok := c.Tenants[tenantID]
	if !ok || t.Name == "" {
		return "", false
	}
	return t.Name, true
}

// subscriptionOf returns a resource's Azure subscription identifier:
// provider.account, the field the OSIRIS JSON specification assigns to
// an Azure subscription ID, or provider.subscription for a document
// from an earlier OSIRIS JSON Producer version that carried it there
// instead.
func subscriptionOf(p document.Provider) string {
	if p.Account != "" {
		return p.Account
	}
	return p.Subscription
}
