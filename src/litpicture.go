package main

// litpicture.go: an instrument's picture (screens/<id>/...png, the small ones in a list or on a chain) on a light page,
// where the player has the faceplates light too: GET /screens/<id>/<file>?light=1. The same turning as the strips'
// (striplight.go; web/panel.js, litColour: the two say the same, TestTheLightIsTheSameHereAndThere), pixel by pixel; a
// picture on a ground of its own is answered as it is.

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"os"
)

// litAt: how light a colour of the dark is on a light ground (panel.js, LIT)
func litAt(l float64) float64 {
	at := [][2]float64{{0, 0.975}, {0.15, 0.96}, {0.22, 0.945}, {0.3, 0.905}, {0.38, 0.85}, {0.46, 0.76}, {0.56, 0.62}, {0.68, 0.5}, {0.8, 0.42}, {0.92, 0.27}, {1, 0.2}}
	for i := 1; i < len(at); i++ {
		if a, b := at[i-1], at[i]; l <= b[0] {
			return a[1] + (b[1]-a[1])*(l-a[0])/(b[0]-a[0])
		}
	}
	return 0.2
}

// litRGB: panel.js, litColour (of what is no text)
func litRGB(r, g, b uint8) (uint8, uint8, uint8) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	gam := func(v float64) uint8 {
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(math.Round(255 * math.Max(0, math.Min(1, v))))
	}
	lr, lg, lb := lin(r), lin(g), lin(b)
	x := math.Cbrt(0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb)
	y := math.Cbrt(0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb)
	z := math.Cbrt(0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb)
	l0 := 0.2104542553*x + 0.793617785*y - 0.0040720468*z
	a := 1.9779984951*x - 2.428592205*y + 0.4505937099*z
	d := 0.0259040371*x + 0.7827717662*y - 0.808675766*z
	ch := math.Hypot(a, d)
	at := litAt(l0)
	l, c := at, ch
	if ch > 0.04 {
		if l0 < 0.45 {
			l, c = at-ch*0.25, ch*0.75
		} else {
			l, c = math.Min(0.62, at+0.14), math.Max(ch, 0.11)
		}
	}
	k := 1.0
	if ch > 0 {
		k = c / ch
	}
	var q [3]float64
	for i := 0; i < 14; i, k = i+1, k*0.9 {
		a, d := a*k, d*k
		u, v, w := l+0.3963377774*a+0.2158037573*d, l-0.1055613458*a-0.0638541728*d, l-0.0894841775*a-1.291485548*d
		u, v, w = u*u*u, v*v*v, w*w*w
		q = [3]float64{4.0767416621*u - 3.3077115913*v + 0.2309699292*w, -1.2684380046*u + 2.6097574011*v - 0.3413193965*w, -0.0041960863*u - 0.7034186147*v + 1.707614701*w}
		if q[0] >= -0.002 && q[0] <= 1.002 && q[1] >= -0.002 && q[1] <= 1.002 && q[2] >= -0.002 && q[2] <= 1.002 {
			break
		}
	}
	return gam(q[0]), gam(q[1]), gam(q[2])
}

// litPicture: the picture as it is on a light page (false: it stays as it is)
func litPicture(raw []byte, own bool) ([]byte, bool) {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)
	h := b.Dy()
	if h >= scrH {
		h = int(math.Round(stripFootY))
	}
	if own || ownPicture(img, h, cBlack) {
		return nil, false
	}
	memo := map[[3]uint8][3]uint8{}
	for i := 0; i+3 < len(img.Pix); i += 4 {
		k := [3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}
		v, ok := memo[k]
		if !ok {
			v[0], v[1], v[2] = litRGB(k[0], k[1], k[2])
			memo[k] = v
		}
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = v[0], v[1], v[2]
	}
	var out bytes.Buffer
	if (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img) != nil {
		return nil, false
	}
	return out.Bytes(), true
}

// serveLit: path's picture turned; false: it is answered as it is
func (h *Host) serveLit(w http.ResponseWriter, id, path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	own := false
	if h.ui != nil && h.ui.ov != nil {
		if set := h.ui.ov.get(h.modulesDir, id); set != nil {
			set.mu.Lock()
			own = set.lightSaid() == "own"
			set.mu.Unlock()
		}
	}
	lit, ok := litPicture(raw, own)
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(lit) //nolint:errcheck
	return true
}
