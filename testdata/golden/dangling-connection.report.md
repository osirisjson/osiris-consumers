# OSIRIS JSON inventory brief

_Generated 2026-01-01T00:00:00Z. Input SHA-256 `f483701705d9be1215821c0bc0113930f1d2205788fbd050b307946aa7be7edc`._

## Snapshot overview

This is an exhaustive inventory report: every resource, connection, and group in
the snapshot is listed in the sections that follow. The values below restate what
the document records; they are not an assessment.

| Field | Value |
| --- | --- |
| Scope | (none) |
| Snapshot timestamp | 2026\-02\-01T09\:00\:00Z |
| OSIRIS JSON Producer | (none) |
| Contents | 1 resources, 1 connections, 0 groups |
| Most frequent resource types | compute\.host (1); 1 types in total |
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

- OSIRIS JSON version: `1.0.0`
- Snapshot timestamp: `2026-02-01T09:00:00Z`
- Generator: (none)
- Validation: `OSIRIS JSON SDK` `test`, profile `basic`, spec `1.0`, 0 errors, 0 warnings

## Disclosure

Whether the input carried each optional region. "absent" means the
document did not include it, not that it is empty or non-compliant.

- Generator metadata: absent
- Scope metadata: absent
- Connections array: observed
- Groups array: absent
- Unknown top-level fields: absent

## Inventory

| Metric | Count |
| --- | --: |
| Resources | 1 |
| Connections | 1 |
| Edges | 1 |
| Groups | 0 |
| Providers | 1 |
| Resource types | 1 |
| Connection types | 1 |
| Resources with no or unknown provider | 0 |
| Structural anomalies | 1 |

## Providers

| Provider | Resources | Resource types |
| --- | --: | --- |
| custom | 1 | compute\.host |

## Resource types

| Type | Count |
| --- | --: |
| compute\.host | 1 |

## Connection types

| Type | Count |
| --- | --: |
| network | 1 |

## Resources

| ID | Type | Name | Provider | Region | Status | State | Out | In | Groups | Carries |
| --- | --- | --- | --- | --- | --- | --- | --: | --: | --- | --- |
| `real` | compute\.host | (none) | custom | (none) | (none) | (none) | 1 | 0 | (none) | (none) |

## Connections

| ID | Type | Source | Target | Direction | Status | Name | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `c-ghost` | network | `real` | `ghost` (unresolved) | (none) | (none) | (none) | target unresolved |

## Structural anomalies

Defensive notes about the document's own references. Not OSIRIS JSON SDK
validation diagnostics and not graded.

| Kind | Subject | Reference | Detail |
| --- | --- | --- | --- |
| `dangling-connection-target` | `c-ghost` | `ghost` | connection \"c\-ghost\" target \"ghost\" is not a resource |

