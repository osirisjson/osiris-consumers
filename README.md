# The OSIRIS JSON Consumers

[![GitHub License](https://img.shields.io/github/license/osirisjson/osiris-consumers?style=flat-square&color=142C49&labelColor=23355F)](https://github.com/osirisjson/osiris-consumers/blob/main/LICENSE)
[![Go Reference](https://img.shields.io/badge/Go-Reference-142C49?style=flat-square&labelColor=23355F&logo=go&logoColor=white)](https://pkg.go.dev/go.osirisjson.org/producers)
[![GitHub Release](https://img.shields.io/github/v/release/osirisjson/osiris-consumers?style=flat-square&color=142C49&labelColor=23355F)](https://github.com/osirisjson/osiris-consumers/releases/latest)
[![GitHub Downloads](https://img.shields.io/github/downloads/osirisjson/osiris-consumers/total?style=flat-square&color=142C49&labelColor=23355F)](https://github.com/osirisjson/osiris-consumers/releases)
[![Docs](https://img.shields.io/badge/Docs_OSIRIS_JSON-142C49?style=flat-square&labelColor=23355F&logo=readthedocs&logoColor=white)](https://docs.osirisjson.org/osiris-consumers/getting-started/)
[![Security Rating](https://sonarcloud.io/api/project_badges/measure?project=osirisjson_osiris-consumers&metric=security_rating)](https://sonarcloud.io/component_measures?metric=security_rating&id=osirisjson_osiris-consumers)

The OSIRIS JSON Consumer reads the snapshot of the [OSIRIS JSON Producers](https://github.com/osirisjson/osiris-producers)
and generates infrastructure reports and editable topology diagrams
generating also structured context for your AI applications.
Once you have the OSIRIS JSON snapshot file, you can work offline
without reconnecting to the original platform.

[OSIRIS JSON](https://github.com/osirisjson/osiris) is an Open
Specification for Infrastructure Resource Interchange Schema.
It defines a vendor-neutral JSON Schema format for describing
infrastructure resources, their properties, provider provenance, groups
and topology relationships across heterogeneous IT and OT environments.

## What OSIRIS JSON Consumers generate

1. **Infrastructure documentation and inventory:** Markdown for AI
   structured context and PDF reports covering resources, connections,
   groups, and provider attribution.
   Unknown resource and relationship types are handled generically
   rather than silently discarded. Large reports generate a companion
   XLSX workbook.
2. **Editable infrastructure topology:** draw.io diagrams built from the
   document's explicit resources and connections, with generic fallback
   nodes for unrecognized types. The source document remains the
   authoritative record; the diagram is a visualization of its contents.

These outputs are based on the OSIRIS JSON snapshot document.
OSIRIS JSON Consumers once installed works completely offline and never
require anything else to generate the reports.
Every document is validated by the built-in [OSIRIS JSON SDK](https://github.com/osirisjson/osiris-sdk)
before it is processed, and unrecognized types are handled without
silently dropping resources.

### Architecture workflow

```mermaid
flowchart TD
    subgraph VP ["Vendor / Platform"]
        A["Hyperscalers, Cloud & Hosting Providers"]
        B["On-Premises<br/>IT and OT"]
    end

    subgraph SP ["The OSIRIS JSON Specification"]
        S["Authoritative source of truth<br/>for the specification and core schema"]
    end

    subgraph PR ["The OSIRIS JSON Producers"]
        P["Discover, Normalize, Redact, Emit"]
        J["OSIRIS JSON Document<br/>Portable point-in-time infrastructure snapshot"]
    end

    subgraph VA ["The OSIRIS JSON SDK"]
        V["Three-level validation"]
    end

    subgraph OC ["The OSIRIS JSON Consumers (This Repository)"]
        C["Read OSIRIS JSON documents"]
        AD["Architecture and inventory reports"]
        AU["Audit-ready documentation"]
        DF["Snapshot diff view<br/>(roadmap)"]
        TP["Editable draw.io<br/>topology generation"]
    end

    subgraph UC ["Under Your Full Control"]
        U["One OSIRIS JSON file<br/>Multiple use cases"]
        M["CMDB / IPAM / DCIM workflows"]
        AI["AI platforms, agents<br/>and MCP servers"]
        X["Custom analytics<br/>and third-party tools"]
    end

    A -->|"Discovered by"| P
    B -->|"Discovered by"| P

    S -. "Defines the format" .-> J
    S -. "Guides implementation" .-> P

    P -->|"Generates"| J
    J -. "Can be validated by" .-> V
    C -->|"Validates with"| V
    J -->|"Consumed by"| C

    C -->|"Generates"| AD
    C -->|"Generates"| AU
    C -. "Planned" .-> DF
    C -->|"Generates"| TP

    J --> U
    U --> M
    U --> AI
    U --> X

    style VP fill:transparent,stroke:#555,stroke-width:1px,color:inherit
    style SP fill:transparent,stroke:#555,stroke-width:1px,color:inherit
    style PR fill:transparent,stroke:#555,stroke-width:2px,color:inherit
    style VA fill:transparent,stroke:#555,stroke-width:1px,color:inherit
    style OC fill:transparent,stroke:#4F7FE7,stroke-width:2px,color:inherit
    style UC fill:transparent,stroke:#555,stroke-width:1px,color:inherit
```

## Installation and getting started

See the [OSIRIS JSON Consumers getting-started guide](https://docs.osirisjson.org/osiris-consumers/getting-started/)
for the project overview, installation guide and other informations.

## Documentation and contributing

Our [contribution guide](CONTRIBUTING.md) walks you through a first
change. You can also [report a specific problem](https://github.com/osirisjson/osiris-consumers/issues),
[meet the maintainer](MAINTAINERS.md) or read our [Code of Conduct](CODE_OF_CONDUCT.md).

## License

Licensed under the [Apache License 2.0](LICENSE).