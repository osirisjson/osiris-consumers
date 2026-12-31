# OSIRIS JSON inventory brief

_Generated 2026-01-01T00:00:00Z. Input SHA-256 `f276b853a7888c024a65c619959c8009c964a9f8c7ce9517435c9a72acf75b99`._

## Snapshot overview

This is an exhaustive inventory report: every resource, connection, and group in
the snapshot is listed in the sections that follow. The values below restate what
the document records; they are not an assessment.

| Field | Value |
| --- | --- |
| Scope | mixed provider |
| Snapshot timestamp | 2026\-02\-01T09\:00\:00Z |
| OSIRIS JSON Producer | manual 1\.0\.0 |
| Contents | 6 resources, 3 connections, 3 groups |
| Most frequent resource types | network\.router (1), network\.switch (1), network\.vnet (1), network\.vpc (1), network\.wireless\.ap (1); 6 types in total |
| Regions recorded on resources | us\-east\-1 (1); 5 resources record no region |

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
- Scope: mixed provider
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
| Resources | 6 |
| Connections | 3 |
| Edges | 3 |
| Groups | 3 |
| Providers | 5 |
| Resource types | 6 |
| Connection types | 3 |
| Resources with no or unknown provider | 0 |
| Structural anomalies | 0 |

## Providers

| Provider | Resources | Resource types |
| --- | --: | --- |
| aws | 1 | network\.vpc |
| azure | 1 | network\.vnet |
| cisco | 1 | network\.switch |
| custom | 2 | network\.router, quantum\.entangler |
| hpe | 1 | network\.wireless\.ap |

## Resource types

| Type | Count |
| --- | --: |
| network\.router | 1 |
| network\.switch | 1 |
| network\.vnet | 1 |
| network\.vpc | 1 |
| network\.wireless\.ap | 1 |
| quantum\.entangler | 1 |

## Connection types

| Type | Count |
| --- | --: |
| network\.peering | 1 |
| network\.vpn | 1 |
| unknown\.linktype | 1 |

## Resources

| ID | Type | Name | Provider | Region | Status | State | Out | In | Groups | Carries |
| --- | --- | --- | --- | --- | --- | --- | --: | --: | --- | --- |
| `aws::vpc-1` | network\.vpc | aws\-vpc | aws | us\-east\-1 | active | (none) | 1 | 0 | grp\-hyperscaler | properties |
| `azure::vnet-1` | network\.vnet | azure\-vnet | azure | (none) | unknown | (none) | 1 | 1 | grp\-hyperscaler | (none) |
| `cisco::sw-1` | network\.switch | LAB\-SW01 | cisco | (none) | active | (none) | 0 | 0 | grp\-edge | properties |
| `future::thing-1` | quantum\.entangler | unknown type on purpose | custom | (none) | active | (none) | 0 | 1 | grp\-edge | (none) |
| `hpe::ap-1` | network\.wireless\.ap | LAB\-AP01 | hpe | (none) | active | (none) | 0 | 0 | grp\-edge | properties |
| `onprem::rtr-1` | network\.router | LAB\-RTR01 | custom | (none) | active | (none) | 1 | 1 | grp\-edge | (none) |

### Resource native identifiers

Provider `native_id` values, carried verbatim and never parsed.

| ID | native_id |
| --- | --- |
| `aws::vpc-1` | `vpc-0abc` |
| `azure::vnet-1` | `/subscriptions/x/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/vnet-1` |
| `cisco::sw-1` | `TST0000001` |
| `hpe::ap-1` | `TST0000002` |

## Connections

| ID | Type | Source | Target | Direction | Status | Name | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `c-aws-azure` | network\.peering | `aws::vpc-1` | `azure::vnet-1` | bidirectional | (none) | (none) | (none) |
| `c-azure-onprem` | network\.vpn | `azure::vnet-1` | `onprem::rtr-1` | bidirectional | (none) | (none) | (none) |
| `c-onprem-future` | unknown\.linktype | `onprem::rtr-1` | `future::thing-1` | (none) | (none) | (none) | (none) |

## Groups

| ID | Type | Name | Members | Children | Carries |
| --- | --- | --- | --: | --: | --- |
| `grp-all` | logical\.domain | All | 0 | 2 | (none) |
| `grp-edge` | logical\.domain | Edge | 4 | 0 | (none) |
| `grp-hyperscaler` | logical\.domain | Hyperscaler | 2 | 0 | (none) |

### All \(grp\-all\)

- Child groups: `grp-hyperscaler`, `grp-edge`

### Edge \(grp\-edge\)

- Members: `onprem::rtr-1`, `future::thing-1`, `cisco::sw-1`, `hpe::ap-1`

### Hyperscaler \(grp\-hyperscaler\)

- Members: `aws::vpc-1`, `azure::vnet-1`

## Structural anomalies

None observed. The document's internal references are all consistent.

