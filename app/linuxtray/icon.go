//go:build linux

package linuxtray

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// iconSizes are the square pixmap sizes advertised to the host. Hosts pick the
// closest one to the size they want to draw.
var iconSizes = []int{22, 24, 32, 48}

// pixmap is the D-Bus type (iiay) used by IconPixmap: width, height and
// ARGB32 data in network byte order.
type pixmap struct {
	W, H int32
	Data []byte
}

// buildPixmaps decodes a PNG and returns it scaled to each of iconSizes.
// Non-square sources are stretched to a square.
func buildPixmaps(pngData []byte) ([]pixmap, error) {
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("decode tray icon PNG: %w", err)
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return nil, fmt.Errorf("tray icon PNG is empty")
	}
	out := make([]pixmap, 0, len(iconSizes))
	for _, s := range iconSizes {
		out = append(out, pixmap{W: int32(s), H: int32(s), Data: scaleARGB(img, s)})
	}
	return out, nil
}

// scaleARGB resamples img to size x size by area averaging in premultiplied
// space and returns non-premultiplied ARGB bytes (A,R,G,B per pixel).
func scaleARGB(img image.Image, size int) []byte {
	b := img.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())
	out := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		y0, y1 := float64(y)*sh/float64(size), float64(y+1)*sh/float64(size)
		for x := 0; x < size; x++ {
			x0, x1 := float64(x)*sw/float64(size), float64(x+1)*sw/float64(size)
			var r, g, bl, a, wsum float64
			for sy := int(y0); float64(sy) < y1 && sy < b.Dy(); sy++ {
				wy := min(y1, float64(sy+1)) - max(y0, float64(sy))
				for sx := int(x0); float64(sx) < x1 && sx < b.Dx(); sx++ {
					w := wy * (min(x1, float64(sx+1)) - max(x0, float64(sx)))
					pr, pg, pb, pa := img.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r += w * float64(pr)
					g += w * float64(pg)
					bl += w * float64(pb)
					a += w * float64(pa)
					wsum += w
				}
			}
			if wsum == 0 {
				continue
			}
			c := color.NRGBA64Model.Convert(color.RGBA64{
				R: uint16(r/wsum + 0.5), G: uint16(g/wsum + 0.5),
				B: uint16(bl/wsum + 0.5), A: uint16(a/wsum + 0.5),
			}).(color.NRGBA64)
			i := (y*size + x) * 4
			out[i], out[i+1], out[i+2], out[i+3] = byte(c.A>>8), byte(c.R>>8), byte(c.G>>8), byte(c.B>>8)
		}
	}
	return out
}
