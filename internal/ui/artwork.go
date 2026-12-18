package ui

import (
	"image"
	"image/color"
	"math"
	"sync"
)

type cachedArtPair struct {
	thumb     image.Image
	cover     image.Image
	accent    color.NRGBA
	hasAccent bool
}

var (
	defaultArtOnce  sync.Once
	defaultThumbImg image.Image
	defaultCoverImg image.Image

	artCacheMu sync.RWMutex
	artCache   = make(map[string]cachedArtPair)
)

// DefaultArtwork returns pre-rendered rounded thumbnail and shadowed cover placeholder images.
func DefaultArtwork() (thumb image.Image, cover image.Image) {
	defaultArtOnce.Do(func() {
		base := generateDefaultCoverBitmap(480)
		defaultThumbImg = PrepareThumbnail(base)
		defaultCoverImg = PrepareLargeCover(base)
	})
	return defaultThumbImg, defaultCoverImg
}

// PrepareArtworkCached reuses processed album art and extracted accent color across tracks sharing a cover hash.
func PrepareArtworkCached(hash string, src image.Image) (thumb image.Image, cover image.Image, accent color.NRGBA, hasAccent bool) {
	if src == nil {
		t, c := DefaultArtwork()
		return t, c, color.NRGBA{}, false
	}
	if hash != "" {
		artCacheMu.RLock()
		pair, ok := artCache[hash]
		artCacheMu.RUnlock()
		if ok {
			return pair.thumb, pair.cover, pair.accent, pair.hasAccent
		}
	}

	thumb = PrepareThumbnail(src)
	cover = PrepareLargeCover(src)
	accent, hasAccent = ExtractCoverAccent(src)

	if hash != "" {
		artCacheMu.Lock()
		if len(artCache) >= 96 {
			artCache = make(map[string]cachedArtPair)
		}
		artCache[hash] = cachedArtPair{
			thumb:     thumb,
			cover:     cover,
			accent:    accent,
			hasAccent: hasAccent,
		}
		artCacheMu.Unlock()
	}
	return thumb, cover, accent, hasAccent
}

// ClearArtworkCache releases cached album thumbnails and covers.
func ClearArtworkCache() {
	artCacheMu.Lock()
	artCache = make(map[string]cachedArtPair)
	artCacheMu.Unlock()
}

// PrepareThumbnail center-crops src to a square, resizes to 84x84, applies rounded corners,
// and composites a delicate soft drop shadow matching docs/screenshot.png.
func PrepareThumbnail(src image.Image) image.Image {
	return renderRoundedWithShadow(src, 84, 5, 2, 10.0, 5.0, 0.22)
}

// PrepareLargeCover center-crops src to a square, resizes to 480x480, applies rounded corners,
// and composites a soft natural drop shadow matching docs/screenshot.png.
func PrepareLargeCover(src image.Image) image.Image {
	return renderRoundedWithShadow(src, 480, 22, 6, 14.0, 18.0, 0.26)
}

func renderRoundedWithShadow(src image.Image, artSize, pad, offsetY int, radius, spread, maxAlpha float64) image.Image {
	rounded := applyRoundedMask(resizeSquare(src, artSize), radius)

	canvasSize := artSize + pad*2
	dst := image.NewNRGBA(image.Rect(0, 0, canvasSize, canvasSize))

	half := float64(artSize) / 2.0
	cx := float64(canvasSize) / 2.0
	cy := float64(canvasSize)/2.0 + float64(offsetY)

	for y := 0; y < canvasSize; y++ {
		dy := math.Abs(float64(y)-cy) - (half - radius)
		for x := 0; x < canvasSize; x++ {
			dx := math.Abs(float64(x)-cx) - (half - radius)
			qx := math.Max(dx, 0)
			qy := math.Max(dy, 0)
			dist := math.Hypot(qx, qy) + math.Min(math.Max(dx, dy), 0) - radius
			if dist < spread {
				var alpha float64
				if dist <= 0 {
					alpha = maxAlpha
				} else {
					t := 1.0 - dist/spread
					alpha = maxAlpha * t * t * t
				}
				if alpha > 0.002 {
					dst.SetNRGBA(x, y, color.NRGBA{R: 10, G: 10, B: 14, A: uint8(alpha * 255)})
				}
			}
		}
	}

	for y := 0; y < artSize; y++ {
		for x := 0; x < artSize; x++ {
			srcCol := rounded.NRGBAAt(x, y)
			if srcCol.A == 0 {
				continue
			}
			dx := x + pad
			dy := y + pad
			if srcCol.A == 255 {
				dst.SetNRGBA(dx, dy, srcCol)
				continue
			}
			bg := dst.NRGBAAt(dx, dy)
			dst.SetNRGBA(dx, dy, blendOver(srcCol, bg))
		}
	}

	return dst
}

func blendOver(fg, bg color.NRGBA) color.NRGBA {
	fa := float64(fg.A) / 255.0
	ba := float64(bg.A) / 255.0
	outA := fa + ba*(1.0-fa)
	if outA <= 0 {
		return color.NRGBA{}
	}
	r := (float64(fg.R)*fa + float64(bg.R)*ba*(1.0-fa)) / outA
	g := (float64(fg.G)*fa + float64(bg.G)*ba*(1.0-fa)) / outA
	b := (float64(fg.B)*fa + float64(bg.B)*ba*(1.0-fa)) / outA
	return color.NRGBA{
		R: clampByte(r),
		G: clampByte(g),
		B: clampByte(b),
		A: clampByte(outA * 255.0),
	}
}

func resizeSquare(src image.Image, targetSize int) *image.NRGBA {
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 || h <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, targetSize, targetSize))
	}

	side := w
	if h < side {
		side = h
	}
	x0 := bounds.Min.X + (w-side)/2
	y0 := bounds.Min.Y + (h-side)/2

	dst := image.NewNRGBA(image.Rect(0, 0, targetSize, targetSize))
	scale := float64(side) / float64(targetSize)

	if scale > 1.5 {
		for y := 0; y < targetSize; y++ {
			sy0 := float64(y) * scale
			sy1 := float64(y+1) * scale
			iy0 := int(math.Floor(sy0))
			iy1 := int(math.Ceil(sy1))
			if iy1 > side {
				iy1 = side
			}
			for x := 0; x < targetSize; x++ {
				sx0 := float64(x) * scale
				sx1 := float64(x+1) * scale
				ix0 := int(math.Floor(sx0))
				ix1 := int(math.Ceil(sx1))
				if ix1 > side {
					ix1 = side
				}

				var rSum, gSum, bSum, aSum, count float64
				for sy := iy0; sy < iy1; sy++ {
					for sx := ix0; sx < ix1; sx++ {
						r, g, b, a := src.At(x0+sx, y0+sy).RGBA()
						rSum += float64(r >> 8)
						gSum += float64(g >> 8)
						bSum += float64(b >> 8)
						aSum += float64(a >> 8)
						count++
					}
				}
				if count > 0 {
					dst.SetNRGBA(x, y, color.NRGBA{
						R: clampByte(rSum / count),
						G: clampByte(gSum / count),
						B: clampByte(bSum / count),
						A: clampByte(aSum / count),
					})
				}
			}
		}
		return dst
	}

	for y := 0; y < targetSize; y++ {
		fy := (float64(y)+0.5)*scale - 0.5
		if fy < 0 {
			fy = 0
		}
		iy := int(fy)
		iy2 := iy + 1
		if iy2 >= side {
			iy2 = side - 1
		}
		wy := fy - float64(iy)

		for x := 0; x < targetSize; x++ {
			fx := (float64(x)+0.5)*scale - 0.5
			if fx < 0 {
				fx = 0
			}
			ix := int(fx)
			ix2 := ix + 1
			if ix2 >= side {
				ix2 = side - 1
			}
			wx := fx - float64(ix)

			c00 := color.NRGBAModel.Convert(src.At(x0+ix, y0+iy)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(x0+ix2, y0+iy)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(x0+ix, y0+iy2)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(x0+ix2, y0+iy2)).(color.NRGBA)

			dst.SetNRGBA(x, y, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, wx, wy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, wx, wy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, wx, wy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, wx, wy),
			})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	return clampByte(top*(1-wy) + bot*wy)
}

func applyRoundedMask(src *image.NRGBA, radius float64) *image.NRGBA {
	b := src.Bounds()
	w := b.Dx()
	h := b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))

	halfW := float64(w) / 2.0
	halfH := float64(h) / 2.0
	cx := halfW - 0.5
	cy := halfH - 0.5

	for y := 0; y < h; y++ {
		dy := math.Abs(float64(y)-cy) - (halfH - radius)
		for x := 0; x < w; x++ {
			col := src.NRGBAAt(x, y)
			dx := math.Abs(float64(x)-cx) - (halfW - radius)
			if dx <= 0 && dy <= 0 {
				dst.SetNRGBA(x, y, col)
				continue
			}
			qx := math.Max(dx, 0)
			qy := math.Max(dy, 0)
			dist := math.Hypot(qx, qy) - radius
			if dist <= -0.75 {
				dst.SetNRGBA(x, y, col)
			} else if dist < 0.75 {
				cov := (0.75 - dist) / 1.5
				col.A = clampByte(float64(col.A) * cov)
				dst.SetNRGBA(x, y, col)
			}
		}
	}
	return dst
}

func generateDefaultCoverBitmap(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx := float64(size) / 2.0
	cy := float64(size) / 2.0

	for y := 0; y < size; y++ {
		ty := float64(y) / float64(size)
		for x := 0; x < size; x++ {
			tx := float64(x) / float64(size)
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / (float64(size) * 0.72)
			if d > 1 {
				d = 1
			}
			r := 48.0 - 16.0*d + 8.0*tx
			g := 52.0 - 16.0*d + 4.0*(1-ty)
			b := 60.0 - 18.0*d

			ringDist := math.Hypot(float64(x)-cx, float64(y)-cy)
			outerR := float64(size) * 0.34
			innerR := float64(size) * 0.115
			if ringDist < outerR && ringDist > innerR {
				groove := math.Sin(ringDist*0.55) * 3.5
				r -= 10 + groove
				g -= 10 + groove
				b -= 10 + groove
			} else if ringDist <= innerR && ringDist > float64(size)*0.03 {
				r = 232.0 - 20.0*(ringDist/innerR)
				g = 122.0 - 14.0*(ringDist/innerR)
				b = 43.0 - 8.0*(ringDist/innerR)
			} else if ringDist <= float64(size)*0.03 {
				r, g, b = 34, 36, 42
			}

			img.SetNRGBA(x, y, color.NRGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: 255,
			})
		}
	}
	return img
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
