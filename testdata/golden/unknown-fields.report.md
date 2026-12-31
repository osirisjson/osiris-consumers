# OSIRIS JSON inventory brief

_Generated 2026-01-01T00:00:00Z. Input SHA-256 `189eff5660f58f12067f4c3cc2de38657e26c7412d730dc70cd8e99ae2e0dab5`._

## Snapshot overview

This is an exhaustive inventory report: every resource, connection, and group in
the snapshot is listed in the sections that follow. The values below restate what
the document records; they are not an assessment.

| Field | Value |
| --- | --- |
| Scope | (none) |
| Snapshot timestamp | 2026\-02\-01T09\:00\:00Z |
| OSIRIS JSON Producer | manual 1\.0\.0 |
| Contents | 2 resources, 1 connections, 1 groups |
| Most frequent resource types | compute\.futuristic (1), network\.futuristic (1); 2 types in total |
| Regions recorded on resources | no resource records a region |

## Table Of Contents

- [Snapshot overview](#snapshot-overview)
- [Document](#document)
- [Disclosure](#disclosure)
- [Inventory](#inventory)
- [Providers](#providers)
- [Resource types](#resource-types)
- [Connection types](#connection-types)
- [Resources](#resources)
- [Connections](#connections)
- [Groups](#groups)
- [Structural anomalies](#structural-anomalies)

## Document

- OSIRIS JSON version: `1.4.0`
- Snapshot timestamp: `2026-02-01T09:00:00Z`
- Generator: manual 1\.0\.0
- Validation: `OSIRIS JSON SDK` `test`, profile `default`, spec `1.0`, 0 errors, 0 warnings

## Disclosure

Whether the input carried each optional region. "absent" means the
document did not include it, not that it is empty or non-compliant.

- Generator metadata: observed
- Scope metadata: absent
- Connections array: observed
- Groups array: observed
- Unknown top-level fields: observed

## Inventory

| Metric | Count |
| --- | --: |
| Resources | 2 |
| Connections | 1 |
| Edges | 1 |
| Groups | 1 |
| Providers | 1 |
| Resource types | 2 |
| Connection types | 1 |
| Resources with no or unknown provider | 0 |
| Structural anomalies | 0 |

## Providers

| Provider | Resources | Resource types |
| --- | --: | --- |
| custom | 2 | compute\.futuristic, network\.futuristic |

## Resource types

| Type | Count |
| --- | --: |
| compute\.futuristic | 1 |
| network\.futuristic | 1 |

## Connection types

| Type | Count |
| --- | --: |
| network\.future | 1 |

## Resources

| ID | Type | Name | Provider | Region | Status | State | Out | In | Groups | Carries |
| --- | --- | --- | --- | --- | --- | --- | --: | --: | --- | --- |
| `r-1` | compute\.futuristic | forward compatible resource | custom | (none) | (none) | (none) | 1 | 0 | g\-1 | properties, extensions, 1 unknown field |
| `r-2` | network\.futuristic | (none) | custom | (none) | (none) | (none) | 0 | 1 | g\-1 | (none) |

## Connections

| ID | Type | Source | Target | Direction | Status | Name | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `c-1` | network\.future | `r-1` | `r-2` | (none) | (none) | (none) | 1 unknown |

## Groups

| ID | Type | Name | Members | Children | Carries |
| --- | --- | --- | --: | --: | --- |
| `g-1` | logical\.future | (none) | 2 | 0 | 1 unknown field |

### g\-1

- Members: `r-1`, `r-2`

## Structural anomalies

None observed. The document's internal references are all consistent.

