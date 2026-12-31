# Changelog

All notable changes to the OSIRIS JSON Consumers module
(`go.osirisjson.org/consumers`) are recorded here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the module is versioned per [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Line width follows [RFC 7994](https://datatracker.ietf.org/doc/html/rfc7994#section-4.3).

A single git tag covers the whole Go module.

## [0.1.1] - 2026-12-31

### Changed

- `INSTALL.md` describes every way to install and update: Homebrew,
  WinGet, Scoop, `.deb`, `.rpm`, release archives and Go.

### Fixed

- `osirisjson-consumer version` reports the release version, not `dev`,
  when the command was installed with `go install ...@VERSION`.

## [0.1.0] - 2026-12-31

First release: `osirisjson-consumer` turns a valid OSIRIS JSON 1.x
document into an inventory report and a draw.io topology.

### Added

#### Command line

- `osirisjson-consumer INPUT` validates the document once and writes
  every artifact: Markdown, PDF, draw.io and, when the document needs
  one, an `.xlsx` workbook. `-o` or `--output-format` writes only one.
- `--rg` limits every artifact of a Microsoft Azure document to the
  selected resource groups and what they connect to directly.
- `--format json` returns a machine-readable result without values from
  the document. Exit codes: `0` success, `1` the document fails
  validation, `2` usage, unreadable input or I/O failure.
- Files are created private and written atomically. An existing file is
  kept unless `--force` is given, and a symlink is never followed.

#### Validation

- Every document is validated in process by the OSIRIS JSON SDK before
  anything is written, and its `V-*` diagnostics are reported unchanged.
  Nothing else needs to be installed.

#### Reports and topology for any document

- Report: exact counts and full tables of resources, connections and
  groups, for any provider. Unknown types are kept and unknown fields
  are disclosed. `--max-rows` bounds each table with a visible notice.
- PDF: a cover, clickable contents, bookmarks and the fingerprint of the
  input document.
- Topology: one node per resource, one line per connection and nested
  groups, on a page sized so that nothing is cut off.
- The same input, options and version always give the same reports and
  topology, apart from the generation time.

#### Provider enrichment

Selected automatically from the document. Each provider gets its own
report, topology and `.xlsx` workbook:

- Microsoft Azure: management group, subscription, resource group,
  virtual network and subnet nesting, with one draw.io layer per
  connection type.
- Amazon AWS: account, region, VPC and subnet nesting.
- Cisco APIC: the fabric by pod, plus one set of artifacts per leaf and
  spine switch.
- Cisco NX-OS: neighbors, and front and rear switch panels with port
  status and VLANs.
- Cisco IOS-XE: neighbors, routing peers and recorded configuration.
- Cisco Catalyst SD-WAN Manager: routers and controllers, with a front
  panel for the Catalyst 8200L.
- HPE Aruba Central: gateways, switches, access points and the links
  between them.

#### For developers

- The `consumer` Go package runs the same capabilities in process. It is
  experimental and may change until v1.
- draw.io shape libraries are built from the provider artwork on every
  pull request that changes it.

### Known limitations

- In this initial release the generated topology offer no opinionated
  views, showing everything in the document, so a large OSIRIS JSON
  snapshot can be hard to read. Use the report and its workbook, or
  `--rg`.
- The PDF for Cisco and HPE Aruba Central uses the general report, not
  the provider's own, custom PDFs will follow in later releases.

[0.1.1]: https://github.com/osirisjson/osiris-consumers/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/osirisjson/osiris-consumers/releases/tag/v0.1.0
