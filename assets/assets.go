// Package assets holds the fonts, images and license texts that are built into Forge.
package assets

import "embed"

// FS contains the Inter fonts, the contact icons and licenses/*.txt.
//
//go:embed *.otf *.png licenses/*.txt manual/*.png manual/index.txt
var FS embed.FS
