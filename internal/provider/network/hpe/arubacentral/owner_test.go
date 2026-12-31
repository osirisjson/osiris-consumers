// Tests for device ownership (owner.go) and the topology page's edge
// routing: a port, radio, or BSSID resolves to its device from the
// document's own "contains" connections or "device_serial" property,
// and parallel or blocked links are bowed apart.

package arubacentral

import (
	"context"
	"testing"

	"go.osirisjson.org/consumers/internal/document"
	"go.osirisjson.org/consumers/internal/graph"
)

func buildInline(t *testing.T, raw string) *graph.Graph {
	t.Helper()
	doc, err := document.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	g, err := graph.Build(context.Background(), doc)
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	return g
}

func TestOwnerIndexResolvesContainsChainsAndSerials(t *testing.T) {
	g := buildInline(t, `{
		"version": "1.0.0",
		"metadata": {"timestamp": "2026-01-15T10:00:00Z"},
		"topology": {
			"resources": [
				{"id": "ap", "type": "osiris.hpe.arubacentral.accesspoint", "name": "LAB-AP01",
					"provider": {"name": "hpe.arubacentral", "native_id": "TST0000001"}},
				{"id": "radio", "type": "osiris.hpe.arubacentral.radio", "name": "radio 0",
					"provider": {"name": "hpe.arubacentral"}},
				{"id": "bssid", "type": "osiris.hpe.arubacentral.bssid", "name": "b",
					"provider": {"name": "hpe.arubacentral"}},
				{"id": "port", "type": "network.interface", "name": "eth0",
					"provider": {"name": "hpe.arubacentral"},
					"properties": {"device_serial": "TST0000001"}},
				{"id": "stray", "type": "network.interface", "name": "eth9",
					"provider": {"name": "hpe.arubacentral"},
					"properties": {"device_serial": "TST9999999"}}
			],
			"connections": [
				{"id": "c1", "type": "contains", "source": "ap", "target": "radio"},
				{"id": "c2", "type": "contains", "source": "radio", "target": "bssid"}
			]
		}
	}`)
	owners := buildOwnerIndex(g)
	for id, want := range map[string]string{
		"ap":    "ap",
		"radio": "ap",
		"bssid": "ap", // access point -> radio -> BSSID
		"port":  "ap", // device_serial matched to provider.native_id
	} {
		if got := owners[id]; got != want {
			t.Errorf("owner of %s = %q, want %q", id, got, want)
		}
	}
	// A serial naming no device in the document asserts no owner.
	if got, ok := owners["stray"]; ok {
		t.Errorf("owner of stray = %q, want none", got)
	}
	if got := owners.name(g, "stray"); got != "(absent)" {
		t.Errorf("name of stray owner = %q, want (absent)", got)
	}
	if got := owners.name(g, "bssid"); got != "LAB-AP01" {
		t.Errorf("name of bssid owner = %q, want LAB-AP01", got)
	}
}

func TestOwnerIndexSurvivesContainsCycle(t *testing.T) {
	g := buildInline(t, `{
		"version": "1.0.0",
		"metadata": {"timestamp": "2026-01-15T10:00:00Z"},
		"topology": {
			"resources": [
				{"id": "a", "type": "network.interface", "provider": {"name": "hpe.arubacentral"}},
				{"id": "b", "type": "network.interface", "provider": {"name": "hpe.arubacentral"}}
			],
			"connections": [
				{"id": "c1", "type": "contains", "source": "a", "target": "b"},
				{"id": "c2", "type": "contains", "source": "b", "target": "a"}
			]
		}
	}`)
	if owners := buildOwnerIndex(g); len(owners) != 0 {
		t.Errorf("owners = %v, want none for a device-less cycle", owners)
	}
}

func TestWaypointRouting(t *testing.T) {
	centers := map[string]point{
		"a": {0, 0},
		"b": {200, 0},
		"c": {400, 0},
		"d": {0, 300},
	}
	// A clear first connection stays straight.
	if _, bent := waypoint(centers, "a", "b", 0); bent {
		t.Error("a-b slot 0 bent, want straight")
	}
	// a-c runs across b: bowed off the line.
	wp, bent := waypoint(centers, "a", "c", 0)
	if !bent || wp[0].y == 0 || wp[0].y != wp[1].y {
		t.Errorf("a-c = %v bent=%v, want both points off the line at one offset", wp, bent)
	}
	// Parallel connections alternate sides, whichever way they are
	// recorded.
	one, _ := waypoint(centers, "a", "d", 1)
	two, _ := waypoint(centers, "d", "a", 2)
	if one[0].x == 0 || two[0].x == 0 || (one[0].x > 0) == (two[0].x > 0) {
		t.Errorf("a-d slots 1 and 2 = %v / %v, want opposite sides", one, two)
	}
	// The points follow the edge's own direction.
	fwd, _ := waypoint(centers, "a", "c", 0)
	rev, _ := waypoint(centers, "c", "a", 0)
	if fwd[0] != rev[1] || fwd[1] != rev[0] {
		t.Errorf("a-c %v and c-a %v should be the same points in opposite order", fwd, rev)
	}
}
