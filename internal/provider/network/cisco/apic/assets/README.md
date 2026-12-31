# OSIRIS JSON Cisco APIC artwork for draw.io

This directory holds hand-drawn front illustrations of Cisco Nexus
hardware found in Cisco ACI fabrics: modular chassis, their line cards,
and one fixed leaf switch.

> [!NOTE]
> No topology page uses this artwork yet. Nothing here is embedded in
> the program. It is kept ready for the work listed under "What is
> missing".

## Which panel a fabric switch gets today

Each leaf and spine of a Cisco APIC document gets its own draw.io file.
The Cisco NX-OS package draws it, with its own confirmed illustrations
(`internal/provider/network/cisco/nxos/assets/README.md`):

- a model confirmed there gets that illustration, on an exact model
  match only;
- any other switch with `eth1/N` ports gets a generated layout, labeled
  `GENERATED LAYOUT - `;
- a switch with no `eth1/N` port, such as a modular spine whose line
  cards sit in other slots, gets the generic page.

A fixed switch that also runs NX-OS standalone belongs in the Cisco
NX-OS directory, where both packages can use it.

## Artwork

| Directory | File model | Hardware | Port layers |
| --- | --- | --- | --- |
| `C9508` | `N9K-C9508` | 8-slot modular chassis | none usable yet (see below) |
| `C9508` | `N9K-C9516` | 16-slot modular chassis | none usable yet (see below) |
| `X9732C` | `N9K-X9732C-EX` | line card | `port-01-cage` to `port-36-cage` |
| `X9736C` | `N9K-X9736C-EX-FX` | line card | `port-01-cage` to `port-36-cage` |
| `9396PX` | `N9K-C9396PX` | fixed leaf with an `N9K-M12PQ` uplink module | `port-01-cage` to `port-48-cage`, `port-2-01-cage` to `port-2-12-cage` |

## What is missing

- **Modular chassis:** OSIRIS JSON documents for Cisco APIC do not yet
  list line cards, supervisors or power supplies, so the program cannot
  know what fills each slot.
- **N9K-C9396PX:** only ports named `eth1/N` are matched to a port layer
  today. The uplink module's `eth2/N` ports need their own mapping to
  `port-2-NN-cage`.

## Policy

- **Confirmed only:** An illustration is added here only after it has
  been drawn and visually reviewed against the real hardware it
  represents. It MUST never be generated or approximated from a vendor
  datasheet or marketing illustration.
- **One model, one illustration:** Nothing is shared or parameterized
  across different models.
- **Only what the document asserts:** The power supplies and supervisors
  of a modular chassis are drawn as hidden layers. One may be shown only
  when the OSIRIS JSON document lists that component; an empty or
  unknown slot stays empty.

## Layout and naming convention

```text
assets/drawio/<family>/<directory>/osiris-json-cisco-<model>-front.svg
assets/drawio/<family>/<directory>/osiris-json-cisco-<model>-rear.svg
assets/drawio/<family>.xml (generated library for draw.io)
```

- `<family>` is the product family (`nexus-9k`).
- `<directory>` is the short model name, as in the table above.
- `<model>` is the full product ID, such as `N9K-C9508`.
- The rear SVG is optional.

## Layer names

The renderer finds things in the artwork by Inkscape layer name
(`inkscape:label`), never by element id or coordinates, so these names
are a contract:

| Layer name | Used for |
| --- | --- |
| `port-NN-cage` | Port `NN` of the switch or line card. Leading zeros are ignored. |
| `port-<module>-NN-cage` | Port `NN` of an expansion module. |
| `port-management-cage`, `port-console-cage` | The management and console ports. |
| `chassis-model-label`, `chassis-model-serial` | Text replaced by the model and serial number, in capital letters. |
| `N9K-PAC-3000W-B-NN` | Hidden power supply group, with `psu-model-label`, `psu-model-serial` and `status-led`. |
| `N9K-SUP-NN` | Hidden supervisor group, with `supervisor-model-label` and `supervisor-model-serial`. |

A port layer is a `rect`, `path`, `circle` or `ellipse` with a plain
`id` (letters, digits, `-`, `_`). Its label must be unique in the file:
a label used twice is ignored. Both supervisors of a chassis currently
use the same two port labels, so neither can be matched yet.

## How to add artwork

1. Draw it in [Inkscape](https://inkscape.org), with the page cropped to
   the artwork. The line cards here are `2965px` wide. Screws and
   airflow patterns can be left out.
2. Name the layers as above and fill in the metadata below.
3. Review it against the real hardware.
4. Save it under the layout above and add it to the table.

## Metadata

Before saving your artwork make sure to add the following metadata:

| Field | Expected Format / Description |
| --- | --- |
| **Title** | `OSIRIS JSON Cisco <MODEL_IN_CAPITAL_LETTERS> <front\|rear> chassis` |
| **Date** | ISO format: `YYYY-MM-DD` |
| **Creator** | `Name Surname` (optionally followed by your website) |
| **Rights** | `https://osirisjson.org/en` |
| **Publisher** | `https://osirisjson.org/en` |
| **Identifier** | `https://osirisjson.org/en` |
| **Source** | `https://osirisjson.org/en` |
| **Description** | A brief technical description of the artwork |
| **Contributors** | A list of contributors formatted as: `Name Surname` (optionally followed by website) |

## Licensing

Every illustration here is original artwork created for the OSIRIS JSON
project, not a vendor-supplied or scraped image, and is covered by this
repository's own root `LICENSE` (Apache-2.0) like any other source file,
no separate license file or notice is needed for this directory. Each
SVG's own embedded metadata (`<metadata>` / `dc:creator` / `dc:date`)
records its own authorship and creation date for provenance, consistent
with that license; it does not modify it.
