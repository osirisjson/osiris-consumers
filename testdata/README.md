# OSIRIS JSON Consumers - test fixtures

Small, reviewed, synthetic OSIRIS JSON documents and the deterministic
artifacts they are expected to produce. Every fixture carries neutral
placeholder data only; none of them represent a capture from a real
infrastructure environment.
Data rules (documentation and reserved ranges only) are in
`CONTRIBUTING.md`.

Placing a document under `valid/`, `osiris/`, or `rendering/` means only
that the OSIRIS JSON SDK accepts it with zero errors. It is not a
statement that the string content is safe, meaningful, or exemplary:
several fixtures deliberately carry hostile or unusual content that a
correct OSIRIS JSON Consumer must still handle without failing.

## Buckets

| Directory | Contract |
|---|---|
| `valid/` | Conforming documents, each isolating one format feature an OSIRIS JSON Consumer must handle. Accepted and processed end to end. |
| `adversarial/` | Documents that must be refused, or that expose a structural anomaly. Each pins one specific failure. |
| `osiris/` | The OSIRIS JSON Producer's own golden documents. The reference for what each OSIRIS JSON Producer emits: every provider enrichment is tested against its own OSIRIS JSON Producer's documents, and the generic path against all of them. |
| `rendering/` | Conforming documents whose string content is hostile by design. Input to renderer-escaping and golden tests. |
| `golden/` | Byte-exact expected Markdown and draw.io artifacts, keyed to the inputs above. Added with the renderers. |

## valid/

| File | Description |
|---|---|
| `no-provider.json` | no recognized provider; generic-first output must still be complete. |
| `mixed-provider.json` | several providers plus an unknown resource and connection type in one document; every provider, type, node, and edge is represented. |
| `unknown-fields.json` | forward compatibility. Declares version `1.4.0` and adds unknown fields at every level. The `1.4.0` version and every `future*` field name are synthetic stand-ins for whatever a later 1.x OSIRIS JSON specification may add; they are not real schema fields or a real specification reference. Unknown data must be preserved, not dropped. |

## adversarial/

Each file is loaded by a test that asserts the exact outcome:

- Malformed or trailing JSON is refused as unreadable input.
- A nonconforming document is refused with the OSIRIS JSON SDK's own
  `V-*` diagnostic code.
- A structurally inconsistent but valid document is reported by the
  graph indexer without dropping anything.

## osiris/

A copy of the OSIRIS JSON Producer's golden documents, laid out by
category, vendor and product, with each OSIRIS JSON Producer's own
README. It is not committed: `scripts/fetch_fixtures.sh` fetches it at a
pinned commit, along with the official OSIRIS JSON examples
(`osiris-examples/`). Never edit a document here: change it in the
OSIRIS JSON Producer, raise the pin and fetch again. A document that appears or changes shape
must be reflected in the list `internal/graph` keeps of every one of
them.

| OSIRIS JSON Producer | OSIRIS JSON Consumers path |
|---|---|
| `hyperscalers/azure` | Microsoft Azure enrichment |
| `hyperscalers/aws` | Amazon AWS enrichment |
| `network/cisco/apic` | Cisco APIC enrichment |
| `network/cisco/nxos` | Cisco NX-OS enrichment |
| `network/cisco/catalyst-sd-wan-manager` | Cisco Catalyst SD-WAN Manager enrichment |
| `network/cisco/iosxe` | Cisco IOS-XE enrichment |
| `network/hpe/arubacentral` | HPE Aruba Central enrichment |

What no golden document covers (a chassis with a confirmed illustration,
a list above the companion threshold) is built inline by the test that
needs it.

## rendering/

| File | Description |
|---|---|
| `injection-strings.json` | resource names and descriptions, a connection name, and a group name carrying HTML such as `<script>`, Markdown headings and table pipes, draw.io cell-break sequences, C0 control characters, and non-ASCII text. The renderers must escape or normalize all of it: no active content in a Markdown viewer, and well-formed draw.io XML. The document is valid input; the point is the output, so it lives here rather than in `valid/`. |

## Validation

Fixtures are checked by the OSIRIS JSON SDK version pinned in `go.mod`.
This repository vendors no schema and implements no validation rule.
