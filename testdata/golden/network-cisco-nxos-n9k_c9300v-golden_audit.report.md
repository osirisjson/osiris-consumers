# OSIRIS JSON Cisco NX-OS switch report for LAB\-N9K01

| Field | Value |
| --- | --- |
| Document fingerprint (SHA-256) | `bd1cc4d021cc3d1040c2f85446eaee6957eb884252f5adb32868dba0838d08ca` |
| Report generated | 2026-01-01T00:00:00Z |
| Snapshot timestamp | 2026\-11\-13T12\:00\:00Z |
| OSIRIS JSON Producer | osirisjson\-producer\-cisco\-nxos |
| OSIRIS JSON Producer version | 0\.2\.2 |
| OSIRIS JSON Producer URL | [https\:\/\/docs\.osirisjson\.org\/osiris\-producers\/network\/cisco](https://docs.osirisjson.org/osiris-producers/network/cisco) |
| Scope name | LAB\-N9K01 |
| Scope description | \(absent\) |
| Scope purpose | audit |
| Scope providers | cisco\.nxos |
| Additional metadata fields | (none) |

## Table Of Contents

- [Switch summary](#switch-summary)
- [Ports](#ports)
- [Interfaces](#interfaces)
- [Port-channels](#port-channels)
- [VLANs](#vlans)
- [VRFs](#vrfs)
- [Discovered neighbours](#discovered-neighbours)
- [Protocol peers](#protocol-peers)
- [Out of scope for this report](#out-of-scope-for-this-report)

## Switch summary

| Field | Value |
| --- | --- |
| Name | LAB\-N9K01 |
| Model | cisco Nexus9000 C9300v Chassis |
| Chassis product ID | N9K\-C9300v |
| Manufacturer | Cisco |
| Serial number | TST0000001 |
| Software version | 10\.6\(4\) |
| BIOS version | \(absent\) |
| Management IP | 203\.0\.113\.200 |
| Memory (MB) | 7882 |
| Port count | 65 |

## Ports

65 port(s) observed in this snapshot.

The complete port list is also available in the accompanying spreadsheet (same file name, `.xlsx` extension) for easier sorting and filtering.

| Field | Count |
| --- | --- |
| Admin up | 1 |
| Admin down | 64 |

By port mode:

| Port mode | Count |
| --- | --: |
| access | 20 |
| routed | 41 |
| trunk | 3 |

## Interfaces

SVIs, loopbacks, and the management interface - this switch's own `network.interface` resources. CDP/LLDP-discovered neighbour interfaces are not included here; see "Discovered neighbours" below.

| Name | Admin status | IP address |
| --- | --- | --- |
| Vlan1 | down | \(absent\) |
| Vlan101 | down | 192\.0\.2\.1 |
| Vlan102 | down | 192\.0\.2\.17 |
| Vlan103 | down | 192\.0\.2\.33 |
| Vlan104 | down | 192\.0\.2\.49 |
| Vlan105 | down | 192\.0\.2\.65 |
| Vlan106 | down | 192\.0\.2\.81 |
| Vlan107 | down | 192\.0\.2\.97 |
| Vlan108 | down | 192\.0\.2\.113 |
| Vlan109 | down | 192\.0\.2\.129 |
| Vlan110 | down | 192\.0\.2\.145 |
| Vlan111 | down | 192\.0\.2\.161 |
| Vlan112 | down | 192\.0\.2\.177 |
| Vlan113 | down | 192\.0\.2\.193 |
| Vlan114 | down | 192\.0\.2\.209 |
| Vlan115 | down | 192\.0\.2\.225 |
| Vlan116 | down | 192\.0\.2\.241 |
| Vlan117 | down | 198\.51\.100\.1 |
| Vlan118 | down | 198\.51\.100\.17 |
| Vlan119 | down | 198\.51\.100\.33 |
| Vlan120 | down | 198\.51\.100\.49 |
| loopback0 | up | \(absent\) |
| loopback10 | up | \(absent\) |
| loopback11 | up | \(absent\) |
| loopback12 | up | \(absent\) |
| loopback13 | up | \(absent\) |
| loopback14 | up | \(absent\) |
| loopback15 | up | \(absent\) |
| loopback16 | up | \(absent\) |
| loopback17 | up | \(absent\) |
| loopback18 | up | \(absent\) |
| loopback19 | up | \(absent\) |

## Port-channels

No `network.interface.lag` resources in this document.

## VLANs

| VLAN ID | Name | Admin state |
| --: | --- | --- |
| 1 | default | noshutdown |
| 101 | LAB\-CORP\-USERS | noshutdown |
| 102 | LAB\-CORP\-WIFI | noshutdown |
| 103 | LAB\-SHARED\-DNS | noshutdown |
| 104 | LAB\-SHARED\-TOOLS | noshutdown |
| 105 | LAB\-DATA\-DB | noshutdown |
| 106 | LAB\-DATA\-STORAGE | noshutdown |
| 107 | LAB\-DMZ\-WEB | noshutdown |
| 108 | LAB\-DMZ\-API | noshutdown |
| 109 | LAB\-SEC\-MONITOR | noshutdown |
| 110 | LAB\-SEC\-LOGS | noshutdown |
| 111 | LAB\-OT\-SCADA | noshutdown |
| 112 | LAB\-OT\-PLC | noshutdown |
| 113 | LAB\-DEV\-APP | noshutdown |
| 114 | LAB\-DEV\-CI | noshutdown |
| 115 | LAB\-TEST\-APP | noshutdown |
| 116 | LAB\-TEST\-SANDBOX | noshutdown |
| 117 | LAB\-BACKUP\-REPO | noshutdown |
| 118 | LAB\-BACKUP\-DR | noshutdown |
| 119 | LAB\-EDGE\-SERVICES | noshutdown |
| 120 | LAB\-EDGE\-TRANSIT | noshutdown |

## VRFs

| Name | VRF ID | Route distinguisher | State | Members |
| --- | --- | --- | --- | --: |
| VRF\-BACKUP | 12 | 0\:0 | Up | 3 |
| VRF\-CORP | 4 | 0\:0 | Up | 3 |
| VRF\-DATA | 6 | 0\:0 | Up | 3 |
| VRF\-DEV | 10 | 0\:0 | Up | 3 |
| VRF\-DMZ | 7 | 0\:0 | Up | 3 |
| VRF\-EDGE | 13 | 0\:0 | Up | 3 |
| VRF\-OT | 9 | 0\:0 | Up | 3 |
| VRF\-SECURITY | 8 | 0\:0 | Up | 3 |
| VRF\-SERVICES | 5 | 0\:0 | Up | 3 |
| VRF\-TEST | 11 | 0\:0 | Up | 3 |
| default | 1 | 0\:0 | Up | 43 |
| egress\-loadbalance\-resolution\- | 3 | 0\:0 | Up | 0 |
| management | 2 | 0\:0 | Up | 1 |

## Discovered neighbours

No CDP/LLDP-discovered neighbours in this document.

## Protocol peers

1 session(s) with a peer this snapshot references but does not inventory. A session is not evidence of a direct physical link.

The complete protocol peer list is also available in the accompanying spreadsheet (same file name, `.xlsx` extension) for easier sorting and filtering.

| Peer | Address | Remote AS | Connection type | Local | State | VRF |
| --- | --- | --- | --- | --- | --- | --- |
| bgp\-neighbor\:203\.0\.113\.6 | 203\.0\.113\.6 | 64497 | network\.bgp | LAB\-N9K01 | Idle | default |

## Out of scope for this report

This report curates the switch's own chassis inventory, port and interface census, port-channel and VLAN inventory, VRF inventory, CDP/LLDP-discovered neighbour census, and protocol peers. Above a certain size, ports, interfaces, VLANs, and neighbours move to aggregate counts only in this Markdown file.

This document's inventory is large enough that those complete per-item lists live in the accompanying .xlsx spreadsheet instead (see the invite notes in the sections above), not in this Markdown file.

Either way, the generic OSIRIS JSON inventory (the format-neutral path of OSIRIS JSON Consumers) represents every resource, connection, and group with no semantic loss, for anything neither this report nor its spreadsheet covers.

This is a point-in-time snapshot, not live or historical telemetry: OSIRIS JSON describes topology and inventory state, not a monitoring feed.

Coverage may grow in a future release of the OSIRIS JSON Producer for Cisco NX-OS - see [https\:\/\/docs\.osirisjson\.org\/osiris\-producers\/network\/cisco](https://docs.osirisjson.org/osiris-producers/network/cisco) for what it currently emits.

