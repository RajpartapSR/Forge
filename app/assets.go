package app

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/png"

	"forge/assets"
	"forge/gfx"
)

// Assets are decoded once at start-up.
type Assets struct {
	Regular, Medium, SemiBold, Bold *gfx.Family
	Discord, Gmail, Reddit          *image.RGBA
	GitHub, GitHubLight             *image.RGBA // the GitHub mark in black (light theme) and in white (dark theme)
}

func loadImage(name string) *image.RGBA {
	b, err := assets.FS.ReadFile(name)
	if err != nil {
		panic(err)
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	out := image.NewRGBA(im.Bounds())
	draw.Draw(out, out.Bounds(), im, im.Bounds().Min, draw.Src)
	return out
}

func family(name string) *gfx.Family {
	b, err := assets.FS.ReadFile(name)
	if err != nil {
		panic(err)
	}
	f, err := gfx.NewFamily(b)
	if err != nil {
		panic(err)
	}
	return f
}

func LoadAssets() *Assets {
	a := &Assets{
		Regular: family("Inter-Regular.otf"), Medium: family("Inter-Medium.otf"),
		SemiBold: family("Inter-SemiBold.otf"), Bold: family("Inter-Bold.otf"),
		Discord: loadImage("discord.png"),
		Gmail:   loadImage("gmail.png"), Reddit: loadImage("reddit.png"),
		GitHub: loadImage("github.png"), GitHubLight: loadImage("github-light.png"),
	}
	return a
}
