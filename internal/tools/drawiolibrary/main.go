// Command drawiolibrary builds the draw.io shape libraries from the
// hand-drawn artwork each provider keeps under its own assets/drawio/
// directory.
//
// It writes one library per provider and product family, holding every
// SVG of that family as a shape with a connection point on each port
// cage, so a diagram drawn by hand snaps its lines onto the same port
// centers the generated topology uses. A new provider directory or a
// new SVG needs no change here. In draw.io, open a library with
// File > Open Library.
//
// The libraries are build output and are never committed: the draw.io
// library workflow builds them for every pull request that changes the
// artwork.
//
// Usage, from the repository root:
//
//	go run ./internal/tools/drawiolibrary [-out dist/drawio]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"go.osirisjson.org/consumers/internal/render/drawio/artwork"
)

// providerRoot is the directory, relative to the repository root, that
// holds every provider as <category>/<vendor>[/<product>].
const providerRoot = "internal/provider"

// sharedFamily is the directory of the building blocks generated panels
// are composed from: single ports and empty bodies, not a device.
const sharedFamily = "shared"

// shapeWidth is the width a shape is dropped onto a diagram at, in
// draw.io user units (its height follows the artwork's aspect ratio):
// readable on an A3 page without filling it.
const shapeWidth = 1560

// shapeTexts blanks the placeholder serial number the artwork carries:
// a shape from a library describes no particular device.
var shapeTexts = map[string]string{"chassis-model-serial": ""}

func main() {
	out := flag.String("out", filepath.Join("dist", "drawio"), "directory to write the libraries to")
	flag.Parse()
	if err := run(os.DirFS("."), *out); err != nil {
		fmt.Fprintln(os.Stderr, "drawiolibrary:", err)
		os.Exit(1)
	}
}

// run builds every library of the repository tree repo into directory
// out and prints one line per library.
func run(repo fs.FS, out string) error {
	families, err := findArtwork(repo)
	if err != nil {
		return err
	}
	if len(families) == 0 {
		return fmt.Errorf("no artwork under %s", providerRoot)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, f := range families {
		lib, err := f.build(repo)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, f.fileName()), lib, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d shapes, %d bytes\n", f.fileName(), len(f.files), len(lib))
	}
	return nil
}

// A family is the artwork of one provider's product family.
type family struct {
	provider string   // vendor and product joined with "-", e.g. "cisco-nxos"
	name     string   // e.g. "nexus-9k"
	files    []string // SVG paths, sorted by file name
}

// fileName returns the library's file name. It carries the provider,
// since two providers can both have a family of the same name.
func (f family) fileName() string {
	return "osirisjson-" + f.provider + "-" + f.name + ".xml"
}

// findArtwork returns every family with at least one SVG at
// providerRoot/<category>/<vendor>[/<product>]/assets/drawio/<family>/,
// at any depth below it, sorted by library file name.
func findArtwork(repo fs.FS) ([]family, error) {
	byName := map[string]*family{}
	err := fs.WalkDir(repo, providerRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".svg" {
			return err
		}
		owner, art, ok := strings.Cut(strings.TrimPrefix(p, providerRoot+"/"), "/assets/drawio/")
		if !ok {
			return nil
		}
		name, _, nested := strings.Cut(art, "/")
		if name == sharedFamily {
			return nil
		}
		_, provider, hasVendor := strings.Cut(owner, "/")
		if !nested || !hasVendor {
			return fmt.Errorf("%s: want %s/<category>/<vendor>/assets/drawio/<family>/", p, providerRoot)
		}
		f := family{provider: strings.ReplaceAll(provider, "/", "-"), name: name}
		if byName[f.fileName()] == nil {
			byName[f.fileName()] = &f
		}
		known := byName[f.fileName()]
		known.files = append(known.files, p)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("finding artwork: %w", err)
	}
	out := make([]family, 0, len(byName))
	for _, f := range byName {
		sort.Slice(f.files, func(i, j int) bool {
			a, b := path.Base(f.files[i]), path.Base(f.files[j])
			if a != b {
				return a < b
			}
			return f.files[i] < f.files[j]
		})
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].fileName() < out[j].fileName() })
	return out, nil
}

// build returns the family's library, each shape titled after its SVG
// file.
func (f family) build(repo fs.FS) ([]byte, error) {
	entries := make([]artwork.LibraryEntry, len(f.files))
	for i, p := range f.files {
		svg, err := fs.ReadFile(repo, p)
		if err != nil {
			return nil, err
		}
		art, err := artwork.Parse(svg)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		title := strings.TrimSuffix(path.Base(p), ".svg")
		entries[i] = artwork.LibraryEntry{Title: title, Art: art, Width: shapeWidth, Texts: shapeTexts}
	}
	notice := "OSIRIS JSON draw.io shape library (" + f.provider + ", " + f.name + ")\n" +
		"https://osirisjson.org\n" +
		"Licensed under the Apache License, Version 2.0\n" +
		"SPDX-License-Identifier: Apache-2.0\n" +
		"This file is generated from the SVG artwork; do not edit by hand."
	var b bytes.Buffer
	if err := artwork.WriteLibrary(&b, notice, entries); err != nil {
		return nil, fmt.Errorf("%s: %w", f.fileName(), err)
	}
	return b.Bytes(), nil
}
