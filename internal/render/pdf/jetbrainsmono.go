// This file embeds the JetBrains Mono Regular and Bold static TrueType
// instances, the only two faces this package draws with.
//
// Only the static Regular and Bold instances are kept: a PDF viewer
// cannot interpret a variable-weight file, and this package needs
// exactly two weights. The files are those of the official JetBrains
// Mono 2.304 release, unmodified, under the SIL Open Font License 1.1
// (font/jetbrainsmono/OFL.txt).
//
// The complete, unsubsetted font program for each weight (roughly 270KB
// before compression) is written into every PDF, regardless of how much
// text the document uses. Subsetting is deliberately out of scope: it
// is a file-size optimization, not a correctness requirement.
package pdf

import _ "embed"

//go:embed font/jetbrainsmono/JetBrainsMono-Regular.ttf
var jetBrainsMonoRegularTTF []byte

//go:embed font/jetbrainsmono/JetBrainsMono-Bold.ttf
var jetBrainsMonoBoldTTF []byte

// jetBrainsMonoRegular and jetBrainsMonoBold are parsed once, at
// package initialization, from the embedded files above. A parse
// failure here can only mean one of those compile-time assets is
// corrupt, a build-time defect no caller can recover from, so it panics.
var (
	jetBrainsMonoRegular = mustParseTTF(jetBrainsMonoRegularTTF)
	jetBrainsMonoBold    = mustParseTTF(jetBrainsMonoBoldTTF)
)

func mustParseTTF(data []byte) *ttfFont {
	f, err := parseTTF(data)
	if err != nil {
		panic("pdf: embedded JetBrains Mono asset failed to parse: " + err.Error())
	}
	return f
}
