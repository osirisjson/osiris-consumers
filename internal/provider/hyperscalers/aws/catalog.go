// This file reads what the OSIRIS JSON Producer for Amazon AWS records
// about the snapshot itself in "metadata": its account and organization
// catalog, the outcome of each core collection operation, and the
// services it attempted. All are read best-effort: a missing or
// malformed member yields empty values, never an invented name or
// outcome.
package aws

import (
	"encoding/json"
	"sort"

	"go.osirisjson.org/consumers/internal/document"
)

// Coverage values the catalog uses for an account.
const (
	coverageExported      = "exported"
	coverageReferenceOnly = "reference_only"
)

// catalog is the decoded "metadata.osiris.aws" object.
type catalog struct {
	Accounts      map[string]catalogAccount      `json:"accounts"`
	Organizations map[string]catalogOrganization `json:"organizations"`
	Coverage      struct {
		CoreComplete         *bool           `json:"core_complete"`
		CoreOperations       []CoreOperation `json:"core_operations"`
		UnverifiedPagination []string        `json:"unverified_pagination"`
	} `json:"coverage"`
}

// catalogAccount is one account entry; every field may be empty.
type catalogAccount struct {
	Coverage       string `json:"coverage"`
	Name           string `json:"name"`
	OrganizationID string `json:"organization_id"`
}

type catalogOrganization struct {
	ManagementAccountID string `json:"management_account_id"`
}

// CoreOperation is the recorded outcome of one core collection call.
type CoreOperation struct {
	Service   string `json:"service"`
	Operation string `json:"operation"`
	Outcome   string `json:"outcome"`
	Pages     *int   `json:"pages"`
	Items     *int   `json:"items"`
}

func decodeCatalog(md document.Metadata) catalog {
	var c catalog
	if json.Unmarshal(md.Extra["osiris.aws"], &c) != nil {
		return catalog{}
	}
	return c
}

// serviceCoverage is the decoded "metadata.coverage" object.
type serviceCoverage struct {
	Attempted []string `json:"services_attempted"`
	Succeeded []string `json:"services_succeeded"`
}

func decodeServiceCoverage(md document.Metadata) serviceCoverage {
	var c serviceCoverage
	if json.Unmarshal(md.Extra["coverage"], &c) != nil {
		return serviceCoverage{}
	}
	sort.Strings(c.Attempted)
	sort.Strings(c.Succeeded)
	return c
}

// scope is the subset of "metadata.scope" this package discloses.
type scope struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Purpose      string   `json:"purpose"`
	Providers    []string `json:"providers"`
	Accounts     []string `json:"accounts"`
	Regions      []string `json:"regions"`
	Environments []string `json:"environments"`
}

func decodeScope(md document.Metadata) scope {
	var s scope
	_ = json.Unmarshal(md.Scope, &s)
	return s
}

// accountTitle is "name (id)", or the bare identifier when the catalog
// has no name for it.
func (c catalog) accountTitle(id string) string {
	if n := c.Accounts[id].Name; n != "" {
		return n + " (" + id + ")"
	}
	return id
}
