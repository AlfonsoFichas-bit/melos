package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// ExtractCoverAccent analyzes an album cover image and returns its most vibrant representative accent color.
// Returns (color, false) if the image is nil or effectively monochrome/grayscale.
func ExtractCoverAccent(src image.Image) (color.NRGBA, bool) {
	if src == nil {
		return color.NRGBA{}, false
	}

	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w <= 0 || h <= 0 {
		return color.NRGBA{}, false
	}

	const sampleGrid = 48
	const numBins = 24 // 15-degree hue buckets

	type hueBin struct {
		weight float64
		rSum   float64
		gSum   float64
		bSum   float64
	}
	var bins [numBins]hueBin

	stepX := float64(w) / float64(sampleGrid)
	stepY := float64(h) / float64(sampleGrid)

	for sy := 0; sy < sampleGrid; sy++ {
		py := b.Min.Y + int((float64(sy)+0.5)*stepY)
		if py >= b.Max.Y {
			py = b.Max.Y - 1
		}
		for sx := 0; sx < sampleGrid; sx++ {
			px := b.Min.X + int((float64(sx)+0.5)*stepX)
			if px >= b.Max.X {
				px = b.Max.X - 1
			}

			c := color.NRGBAModel.Convert(src.At(px, py)).(color.NRGBA)
			if c.A < 180 {
				continue
			}

			rf := float64(c.R) / 255.0
			gf := float64(c.G) / 255.0
			bf := float64(c.B) / 255.0

			hue, sat, lit := rgbToHSL(rf, gf, bf)
			// Skip near-neutral grays, near-blacks, and blown-out whites
			if sat < 0.16 || lit < 0.11 || lit > 0.90 {
				continue
			}

			// Favor rich, saturated, mid-lightness colors that read cleanly as accents
			litScore := 1.0 - math.Abs(lit-0.50)*1.45
			if litScore < 0.12 {
				litScore = 0.12
			}
			satScore := 0.25 + 0.75*sat*sat
			weight := satScore * litScore

			binIdx := int(math.Floor(hue/15.0)) % numBins
			if binIdx < 0 {
				binIdx += numBins
			}
			bins[binIdx].weight += weight
			bins[binIdx].rSum += rf * weight
			bins[binIdx].gSum += gf * weight
			bins[binIdx].bSum += bf * weight
		}
	}

	bestIdx := -1
	bestWeight := 0.0
	for i := 0; i < numBins; i++ {
		// Smooth across adjacent bins to avoid splitting a dominant hue on a boundary
		prev := (i + numBins - 1) % numBins
		next := (i + 1) % numBins
		score := bins[i].weight + 0.35*bins[prev].weight + 0.35*bins[next].weight
		if bins[i].weight > 0 && score > bestWeight {
			bestWeight = score
			bestIdx = i
		}
	}

	if bestIdx < 0 || bins[bestIdx].weight < 1.2 {
		return color.NRGBA{}, false
	}

	win := bins[bestIdx]
	avgR := win.rSum / win.weight
	avgG := win.gSum / win.weight
	avgB := win.bSum / win.weight

	return color.NRGBA{
		R: clampByte(avgR * 255.0),
		G: clampByte(avgG * 255.0),
		B: clampByte(avgB * 255.0),
		A: 255,
	}, true
}

// DeriveDynamicPalette harmonizes a Light or Dark base palette to follow an extracted album cover color.
func DeriveDynamicPalette(base Palette, coverAccent color.NRGBA, enabled bool) Palette {
	if !enabled {
		return base
	}

	h, s, l := rgbToHSL(
		float64(coverAccent.R)/255.0,
		float64(coverAccent.G)/255.0,
		float64(coverAccent.B)/255.0,
	)

	p := base
	if !base.IsDark {
		// Light mode: crisp, readable accent + delicate airy tint on surfaces
		accS := clampFloat(s, 0.56, 0.86)
		accL := clampFloat(l, 0.42, 0.53)
		// Slightly lower lightness for yellow/lime hues so they stay legible on light surfaces
		if h >= 42 && h <= 165 && accL > 0.44 {
			accL = 0.44
		}

		accent := hslToNRGBA(h, accS, accL)
		accentBorder := hslToNRGBA(h, clampFloat(accS+0.04, 0.55, 0.90), clampFloat(accL-0.12, 0.24, 0.44))
		tintRef := hslToNRGBA(h, clampFloat(s*0.65, 0.25, 0.55), 0.55)

		p.Accent = accent
		p.AccentBorder = accentBorder
		p.SearchFocus = accent
		p.PlayerBG = mixNRGBA(base.PlayerBG, tintRef, 0.045)
		p.ToolbarBG = mixNRGBA(base.ToolbarBG, tintRef, 0.03)
		p.OverlayBG = p.ToolbarBG
		p.ListBG = mixNRGBA(base.ListBG, tintRef, 0.015)
		p.RowActive = mixNRGBA(base.RowActive, tintRef, 0.11)
		p.RowHover = mixNRGBA(base.RowHover, tintRef, 0.06)
		p.BtnHover = mixNRGBA(base.BtnHover, tintRef, 0.09)
		p.TrackBG = mixNRGBA(base.TrackBG, tintRef, 0.07)
		p.TrackBorder = mixNRGBA(base.TrackBorder, tintRef, 0.10)
		p.Divider = mixNRGBA(base.Divider, tintRef, 0.08)
		p.SearchBorder = mixNRGBA(base.SearchBorder, tintRef, 0.08)
		return p
	}

	// Dark mode: luminous cover accent + deep moody ambient surface tinting
	accS := clampFloat(s, 0.58, 0.88)
	accL := clampFloat(l, 0.54, 0.65)
	if h >= 210 && h <= 275 && accL < 0.62 {
		accL = 0.62 // keep blues/indigos clearly visible on dark backgrounds
	}

	accent := hslToNRGBA(h, accS, accL)
	accentBorder := hslToNRGBA(h, clampFloat(accS, 0.52, 0.88), clampFloat(accL-0.16, 0.30, 0.52))
	tintDark := hslToNRGBA(h, clampFloat(s*0.75, 0.30, 0.65), 0.48)

	p.Accent = accent
	p.AccentBorder = accentBorder
	p.SearchFocus = accent
	p.PlayerBG = mixNRGBA(base.PlayerBG, tintDark, 0.11)
	p.ListBG = mixNRGBA(base.ListBG, tintDark, 0.07)
	p.ToolbarBG = mixNRGBA(base.ToolbarBG, tintDark, 0.09)
	p.OverlayBG = p.ToolbarBG
	p.SearchBG = mixNRGBA(base.SearchBG, tintDark, 0.08)
	p.RowActive = mixNRGBA(base.RowActive, tintDark, 0.19)
	p.RowHover = mixNRGBA(base.RowHover, tintDark, 0.11)
	p.BtnHover = mixNRGBA(base.BtnHover, tintDark, 0.15)
	p.TrackBG = mixNRGBA(base.TrackBG, tintDark, 0.14)
	p.TrackBorder = mixNRGBA(base.TrackBorder, tintDark, 0.18)
	p.Divider = mixNRGBA(base.Divider, tintDark, 0.16)
	p.SearchBorder = mixNRGBA(base.SearchBorder, tintDark, 0.16)
	return p
}

// ApplyPaletteTranslucency adapts surface, border, and highlight alpha channels when per-pixel
// OS desktop blur is active, keeping text, icons, artwork, and accents 100% crisp (alpha 255).
func ApplyPaletteTranslucency(p Palette, perPixel bool, surfaceAlpha uint8) Palette {
	if !perPixel || surfaceAlpha >= 0xFF {
		p.PerPixelTranslucent = false
		p.SurfaceAlpha = 0xFF
		return p
	}

	p.PerPixelTranslucent = true
	p.SurfaceAlpha = surfaceAlpha

	af := float64(surfaceAlpha)
	p.PlayerBG.A = surfaceAlpha
	p.ListBG.A = clampByte(af + 8)
	p.ToolbarBG.A = clampByte(af + 12)
	p.SearchBG.A = clampByte(af + 36)

	// Keep 1px structural dividers & outer frame slightly denser than adjacent panes so seams stay crisp
	p.Divider.A = clampByte(af + (255.0-af)*0.40)

	// Keep modals and popup menus nearly solid so settings/menu labels stay effortless to read
	p.OverlayBG.A = 0xF6

	p.TrackBG.A = clampByte(af * 0.72)
	p.TrackBorder.A = clampByte(af * 0.86)

	// Translucent highlight overlays so active/hovered rows remain frosted instead of opaque blocks
	if !p.IsDark {
		activeTint := mixNRGBA(p.RowActive, p.TextPrimary, 0.16)
		p.RowActive = color.NRGBA{R: activeTint.R, G: activeTint.G, B: activeTint.B, A: 0x52}
		hoverTint := mixNRGBA(p.RowHover, p.TextPrimary, 0.10)
		p.RowHover = color.NRGBA{R: hoverTint.R, G: hoverTint.G, B: hoverTint.B, A: 0x30}
		btnTint := mixNRGBA(p.BtnHover, p.TextPrimary, 0.12)
		p.BtnHover = color.NRGBA{R: btnTint.R, G: btnTint.G, B: btnTint.B, A: 0x3C}
	} else {
		activeTint := mixNRGBA(p.RowActive, p.TextPrimary, 0.14)
		p.RowActive = color.NRGBA{R: activeTint.R, G: activeTint.G, B: activeTint.B, A: 0x58}
		hoverTint := mixNRGBA(p.RowHover, p.TextPrimary, 0.09)
		p.RowHover = color.NRGBA{R: hoverTint.R, G: hoverTint.G, B: hoverTint.B, A: 0x36}
		btnTint := mixNRGBA(p.BtnHover, p.TextPrimary, 0.11)
		p.BtnHover = color.NRGBA{R: btnTint.R, G: btnTint.G, B: btnTint.B, A: 0x46}
	}

	return p
}

func nrgbaHex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func mixNRGBA(a, b color.NRGBA, t float64) color.NRGBA {
	t = clamp01(t)
	return color.NRGBA{
		R: clampByte(float64(a.R)*(1-t) + float64(b.R)*t),
		G: clampByte(float64(a.G)*(1-t) + float64(b.G)*t),
		B: clampByte(float64(a.B)*(1-t) + float64(b.B)*t),
		A: a.A,
	}
}

func rgbToHSL(r, g, b float64) (h, s, l float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l = (maxC + minC) / 2.0

	if maxC == minC {
		return 0, 0, l
	}

	d := maxC - minC
	if l > 0.5 {
		s = d / (2.0 - maxC - minC)
	} else {
		s = d / (maxC + minC)
	}

	switch maxC {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60.0
	return h, s, l
}

func hslToNRGBA(h, s, l float64) color.NRGBA {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := l - c/2

	var r1, g1, b1 float64
	switch {
	case h < 60:
		r1, g1, b1 = c, x, 0
	case h < 120:
		r1, g1, b1 = x, c, 0
	case h < 180:
		r1, g1, b1 = 0, c, x
	case h < 240:
		r1, g1, b1 = 0, x, c
	case h < 300:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}

	return color.NRGBA{
		R: clampByte((r1 + m) * 255.0),
		G: clampByte((g1 + m) * 255.0),
		B: clampByte((b1 + m) * 255.0),
		A: 255,
	}
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
