# OSIRIS JSON inventory brief

_Generated 2026-01-01T00:00:00Z. Input SHA-256 `f917e7533ce9e81c83c31fe105d0da50b1b53892f2848c9f5e8fad63fcbaabac`._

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
| Most frequent resource types | compute\.host (1), network\.link (1); 2 types in total |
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
| custom | 2 | compute\.host, network\.link |

## Resource types

| Type | Count |
| --- | --: |
| compute\.host | 1 |
| network\.link | 1 |

## Connection types

| Type | Count |
| --- | --: |
| network | 1 |

## Resources

| ID | Type | Name | Provider | Region | Status | State | Out | In | Groups | Carries |
| --- | --- | --- | --- | --- | --- | --- | --: | --: | --- | --- |
| `inj-1` | compute\.host | pipe \| backtick \` asterisk \* underscore \_ bracket \] paren \) | custom | (none) | (none) | (none) | 1 | 0 | inj\-g\-1 | (none) |
| `inj-2` | network\.link | duo lingua UTF\-8 cafe Omega approx c 001F\:� emoji smile grinning \"quotes\" \'apostrophe\' &lt;xml\/&gt; | custom | (none) | (none) | (none) | 0 | 1 | inj\-g\-1 | (none) |

## Connections

| ID | Type | Source | Target | Direction | Status | Name | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `inj-c-1` | network | `inj-1` | `inj-2` | (none) | (none) | \# heading\-like \- list\-like \| table \| row \| | (none) |

## Groups

| ID | Type | Name | Members | Children | Carries |
| --- | --- | --- | --: | --: | --- |
| `inj-g-1` | logical\.group | \]\]&gt;&lt;\/mxCell&gt; &amp; &lt;mxCell value\=\"x\"\/&gt; | 2 | 0 | (none) |

### \]\]&gt;&lt;\/mxCell&gt; &amp; &lt;mxCell value\=\"x\"\/&gt; \(inj\-g\-1\)

- Members: `inj-1`, `inj-2`

## Structural anomalies

None observed. The document's internal references are all consistent.

