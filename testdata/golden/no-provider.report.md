# OSIRIS JSON inventory brief

_Generated 2026-01-01T00:00:00Z. Input SHA-256 `c2369b12f42c6270f8932455e6bd4c2c0b5d2fdb014c8bf4885facf1efa656b4`._

## Snapshot overview

This is an exhaustive inventory report: every resource, connection, and group in
the snapshot is listed in the sections that follow. The values below restate what
the document records; they are not an assessment.

| Field | Value |
| --- | --- |
| Scope | generic lab |
| Snapshot timestamp | 2026\-02\-01T09\:00\:00Z |
| OSIRIS JSON Producer | manual 1\.0\.0 |
| Contents | 2 resources, 1 connections, 1 groups |
| Most frequent resource types | compute\.host (1), network\.switch (1); 2 types in total |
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
- Generator: manual 1\.0\.0
- Scope: generic lab
- Validation: `OSIRIS JSON SDK` `test`, profile `default`, spec `1.0`, 0 errors, 0 warnings

## Disclosure

Whether the input carried each optional region. "absent" means the
document did not include it, not that it is empty or non-compliant.

- Generator metadata: observed
- Scope metadata: observed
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
| custom | 2 | compute\.host, network\.switch |

## Resource types

| Type | Count |
| --- | --: |
| compute\.host | 1 |
| network\.switch | 1 |

## Connection types

| Type | Count |
| --- | --: |
| network | 1 |

## Resources

| ID | Type | Name | Provider | Region | Status | State | Out | In | Groups | Carries |
| --- | --- | --- | --- | --- | --- | --- | --: | --: | --- | --- |
| `node-a` | compute\.host | LAB\-HOST\-01 | custom | (none) | active | (none) | 1 | 0 | grp\-rack | (none) |
| `node-b` | network\.switch | LAB\-SW\-01 | custom | (none) | active | (none) | 0 | 1 | grp\-rack | (none) |

## Connections

| ID | Type | Source | Target | Direction | Status | Name | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `link-ab` | network | `node-a` | `node-b` | bidirectional | (none) | (none) | (none) |

## Groups

| ID | Type | Name | Members | Children | Carries |
| --- | --- | --- | --: | --: | --- |
| `grp-rack` | logical\.location\.rack | Rack 1 | 2 | 0 | (none) |

### Rack 1 \(grp\-rack\)

- Members: `node-a`, `node-b`

## Structural anomalies

None observed. The document's internal references are all consistent.

