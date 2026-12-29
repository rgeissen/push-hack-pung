package main

// striprast.go: the new look drawn in pixels, for a display that has no browser: the Push's.
//
// A device's window is sent a frame's steps (oprec.go) and draws them as vectors (web/panel.js, replayer). Here the same steps are drawn
// into a picture of 960 x 160 pixels, by the same rules: what stands there at scale 1 stands here. Nothing about an instrument is decided
// in this file. Held against WebKit's own drawing of every instrument's pictures by scripts/strip-raster.py (TestStripRaster writes them).
//
// Its colours are premultiplied, as image/draw has them. Shapes are covered by golang.org/x/image/vector, which adds up signed areas and
// stops at one: a stroke is the union of its pieces only while they all turn the same way, so every piece here does.

import (
	"embed"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

//go:embed stripfont/*.ttf
var stripFontFS embed.FS

// ---- the steps, read -------------------------------------------------------------------

// rasOp: one step: its kind, its numbers in order (a list of points apart, in pts), its text and the group it names
type rasOp struct {
	kind byte
	n    []float64
	pts  []float64
	s    []string
}

// readOps reads a list of steps as opRec writes it (no other JSON): "null" where there is none
func readOps(raw []byte) []rasOp {
	var out []rasOp
	i, n := 0, len(raw)
	for i < n && raw[i] != '[' {
		i++
	}
	i++
	for i < n {
		if raw[i] != '[' {
			if raw[i] == ']' {
				return out
			}
			i++
			continue
		}
		var o rasOp
		for i++; i < n && raw[i] != ']'; {
			switch c := raw[i]; {
			case c == ',' || c == ' ' || c == '\n':
				i++
			case c == '"':
				j := i + 1
				plain := true
				for j < n && raw[j] != '"' {
					if raw[j] == '\\' {
						plain = false
						j++
					}
					j++
				}
				s := string(raw[i+1 : min(j, n)])
				if !plain {
					if u, err := strconv.Unquote(`"` + s + `"`); err == nil {
						s = u
					}
				}
				if o.kind == 0 && len(s) > 0 {
					o.kind = s[0]
				} else {
					o.s = append(o.s, s)
				}
				i = j + 1
			case c == '[':
				for i++; i < n && raw[i] != ']'; {
					if raw[i] == ',' {
						i++
						continue
					}
					j := i
					for j < n && raw[j] != ',' && raw[j] != ']' {
						j++
					}
					v, _ := strconv.ParseFloat(string(raw[i:j]), 64)
					o.pts = append(o.pts, v)
					i = j
				}
				i++
			default:
				j := i
				for j < n && raw[j] != ',' && raw[j] != ']' {
					j++
				}
				v, _ := strconv.ParseFloat(string(raw[i:j]), 64)
				o.n = append(o.n, v)
				i = j
			}
		}
		i++
		out = append(out, o)
	}
	return out
}

func rasColour(v float64) color.NRGBA {
	u := uint32(v)
	return color.NRGBA{R: uint8(u >> 24), G: uint8(u >> 16), B: uint8(u >> 8), A: uint8(u)}
}

// ---- the letters -----------------------------------------------------------------------

type rasFaceKey struct {
	name string // the file: mono-500, sans-600, sans-700
	size int32  // in 1/64 of a pixel
}

type rasGlyph struct {
	mask *image.Alpha
	at   image.Point // its corner from the pen's whole pixel
}

type rasGlyphKey struct {
	r   rune
	sub uint8 // the pen's part of a pixel, in quarters
}

type rasFace struct {
	face   font.Face
	glyphs map[rasGlyphKey]rasGlyph
	adv    map[rune]fixed.Int26_6
}

var rasFonts struct {
	sync.Mutex
	parsed map[string]*opentype.Font
}

func rasFont(name string) *opentype.Font {
	rasFonts.Lock()
	defer rasFonts.Unlock()
	if f, ok := rasFonts.parsed[name]; ok {
		return f
	}
	if rasFonts.parsed == nil {
		rasFonts.parsed = map[string]*opentype.Font{}
	}
	raw, _ := stripFontFS.ReadFile("stripfont/" + name + ".ttf")
	f, err := opentype.Parse(raw)
	if err != nil {
		f = nil
	}
	rasFonts.parsed[name] = f
	return f
}

func (r *stripRaster) face(name string, size float64) *rasFace {
	k := rasFaceKey{name, int32(size*64 + 0.5)}
	if f, ok := r.faces[k]; ok {
		return f
	}
	ft := rasFont(name)
	if ft == nil {
		return nil
	}
	fc, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: float64(k.size) / 64, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	if len(r.faces) > 96 { // (a text made smaller to fit its box has a size of its own)
		r.faces = map[rasFaceKey]*rasFace{}
	}
	f := &rasFace{face: fc, glyphs: map[rasGlyphKey]rasGlyph{}, adv: map[rune]fixed.Int26_6{}}
	r.faces[k] = f
	return f
}

func (f *rasFace) advance(c rune) float64 {
	a, ok := f.adv[c]
	if !ok {
		a, _ = f.face.GlyphAdvance(c)
		f.adv[c] = a
	}
	return float64(a) / 64
}

// width: s in this face, its pairs brought together where it is the sans (look_metrics.go: the pairs of a name)
func (f *rasFace) width(s []rune, size, spacing float64, sans bool) float64 {
	w := 0.0
	for i, c := range s {
		if i > 0 {
			w += spacing + kernOf(s[i-1], c, size, sans)
		}
		w += f.advance(c)
	}
	return w
}

func kernOf(a, b rune, size float64, sans bool) float64 {
	if !sans || a > 126 || b > 126 {
		return 0
	}
	return float64(nameKern[string([]byte{byte(a), byte(b)})]) * size / 1000
}

func (f *rasFace) glyph(c rune, sub uint8) rasGlyph {
	k := rasGlyphKey{c, sub}
	if g, ok := f.glyphs[k]; ok {
		return g
	}
	var g rasGlyph
	dr, mask, mp, _, ok := f.face.Glyph(fixed.Point26_6{X: fixed.Int26_6(sub) * 16}, c)
	if ok && !dr.Empty() {
		m := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		for y := 0; y < dr.Dy(); y++ {
			for x := 0; x < dr.Dx(); x++ {
				_, _, _, a := mask.At(mp.X+x, mp.Y+y).RGBA()
				m.Pix[y*m.Stride+x] = rasInk[a>>8]
			}
		}
		g = rasGlyph{mask: m, at: dr.Min}
	}
	f.glyphs[k] = g
	return g
}

// rasInk: how much of a pixel a letter's edge fills, by how much of it is covered. As covered (a gamma of 1) small letters stand thin on a
// dark ground; a browser on a Mac draws them fuller, and that is how the look was chosen (2026-12-26). The gamma is the one that comes
// nearest to it over all instruments (scripts/strip-raster.py).
var rasInk = inkOf(0.62)

func inkOf(gamma float64) (t [256]uint8) {
	for i := range t {
		t[i] = uint8(255*math.Pow(float64(i)/255, gamma) + 0.5)
	}
	return t
}

// ---- the picture -----------------------------------------------------------------------

// rasPlate: a rectangle with round corners, by what it covers of a pixel
type rasPlate struct{ x0, y0, x1, y1, r float64 }

func plateOf(x, y, w, h, r float64) rasPlate {
	return rasPlate{x, y, x + w, y + h, math.Max(0, math.Min(r, math.Min(w/2, h/2)))}
}

// covers: how much of the pixel at x, y lies in it, 0 to 1
func (q *rasPlate) covers(x, y int) float64 {
	px, py := float64(x), float64(y)
	w, h := math.Min(q.x1, px+1)-math.Max(q.x0, px), math.Min(q.y1, py+1)-math.Max(q.y0, py)
	if w <= 0 || h <= 0 {
		return 0
	}
	px, py = px+0.5, py+0.5
	dx, dy := math.Max(q.x0+q.r-px, px-(q.x1-q.r)), math.Max(q.y0+q.r-py, py-(q.y1-q.r))
	if dx > 0 && dy > 0 {
		return math.Max(0, math.Min(1, q.r+0.5-math.Sqrt(dx*dx+dy*dy)))
	}
	return w * h
}

// whole: the columns a..b of row y that it covers entirely (a >= b: none)
func (q *rasPlate) whole(y int) (a, b int) {
	if float64(y) < q.y0 || float64(y+1) > q.y1 {
		return 0, 0
	}
	in := 0.0
	if d := math.Max(q.y0+q.r-float64(y)-0.5, float64(y)+0.5-(q.y1-q.r)); d > 0 {
		in = q.r
	}
	return int(math.Ceil(q.x0 + in)), int(math.Floor(q.x1 - in))
}

type rasClip struct {
	r     image.Rectangle
	round []rasPlate // the plates whose corners count
}

type stripRaster struct {
	faces  map[rasFaceKey]*rasFace
	parsed map[string][]rasOp     // a group's steps, by its name
	pics   map[string]*image.RGBA // ... and its picture
	used   map[string]uint64
	n      uint64
	vec    vector.Rasterizer
	buf    []uint8
}

func newStripRaster() *stripRaster {
	return &stripRaster{faces: map[rasFaceKey]*rasFace{}, parsed: map[string][]rasOp{}, pics: map[string]*image.RGBA{}, used: map[string]uint64{}}
}

// rasPics: how many groups' pictures are kept
const rasPics = 48

type rasTarget struct {
	img  *image.RGBA
	clip rasClip
	save []rasClip
}

// draw: a recorded frame in pixels
func (r *stripRaster) draw(g *opGroup, w, h int) *image.RGBA {
	r.n++
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r.run(&rasTarget{img: img, clip: rasClip{r: img.Rect}}, readOps(g.raw), g.kids)
	for id, at := range r.used {
		if len(r.used) <= rasPics {
			break
		}
		if at < r.n {
			delete(r.used, id)
			delete(r.pics, id)
		}
	}
	return img
}

func (r *stripRaster) group(id string, kids []*opGroup, w, h int) *image.RGBA {
	k := id + "@" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
	r.used[k] = r.n
	if p, ok := r.pics[k]; ok {
		return p
	}
	for _, g := range kids {
		if g.id == id {
			p := image.NewRGBA(image.Rect(0, 0, max(1, w), max(1, h)))
			r.run(&rasTarget{img: p, clip: rasClip{r: p.Rect}}, readOps(g.raw), g.kids)
			r.pics[k] = p
			return p
		}
	}
	return nil
}

func (r *stripRaster) run(t *rasTarget, ops []rasOp, kids []*opGroup) {
	for i := range ops {
		o := &ops[i]
		n := o.n
		at := func(k int) float64 {
			if k < len(n) {
				return n[k]
			}
			return 0
		}
		str := func(k int) string {
			if k < len(o.s) {
				return o.s[k]
			}
			return ""
		}
		switch o.kind {
		case 'r':
			t.rect(at(0), at(1), at(2), at(3), rasColour(at(4)), false)
		case 'L':
			t.rect(at(0), at(1), at(2), at(3), rasColour(at(4)), true)
		case 'D':
			t.rect(at(0), at(1), at(2), at(3), color.NRGBA{A: 170}, false)
		case 'G':
			t.grey(int(at(0)), int(at(1)), int(at(2)), int(at(3)), int(at(4)))
		case 'a':
			r.arc(t, math.Trunc(at(0)), math.Trunc(at(1)), at(2), at(3), at(4), at(5), rasColour(at(6)))
		case 'd':
			r.dot(t, math.Trunc(at(0))+0.5, math.Trunc(at(1))+0.5, at(2), rasColour(at(3)))
		case 'l':
			r.stroke(t, []float64{at(0), at(1), at(2), at(3)}, at(4), rasColour(at(5)), 0, true)
		case 'R':
			r.plate(t, at(0), at(1), at(2), at(3), at(4), rasColour(at(5)), rasColour(at(6)), rasColour(at(7)))
		case 'A':
			r.area(t, o.pts, at(0), rasColour(at(1)), rasColour(at(2)))
		case 'P':
			r.curve(t, o.pts, at(0), rasColour(at(1)), at(2), at(3))
		case 'T': // x, baseline, colour, size, weight, spacing, align, w; the text, the face
			name := "sans-600"
			if str(1) == "m" {
				name = "mono-500"
			} else if at(4) >= 650 {
				name = "sans-700"
			}
			r.text(t, at(0), at(1), str(0), rasColour(at(2)), name, at(3), at(5), int(at(6)), at(7))
		case 't':
			s := strings.ReplaceAll(asciiOnly(str(0)), "\x7f", "±")
			if str(1) == "n" {
				r.text(t, at(0), at(1), s, rasColour(at(2)), "sans-600", 12, 0, -1, at(3)+1)
			} else { // a letter every 7 pixels, as Pung laid it out
				const size, gap = 10.2, 7 - 0.6*10.2
				r.text(t, at(0)+gap/2, at(1)-0.4, strings.ToUpper(s), rasColour(at(2)), "mono-500", size, gap, -1, 0)
			}
		case 's': // x, baseline, colour, face, align, w
			size, name := math.Abs(at(3)), "mono-500"
			if at(3) == -15 {
				size, name = 15, "sans-700"
			}
			x, al, w := at(0), int(at(4)), at(5)
			if al == 0 {
				x += w / 2
			} else if al == 1 {
				x += w
			}
			r.text(t, x, at(1), str(0), rasColour(at(2)), name, size, 0, al, w)
		case 'c':
			t.save = append(t.save, t.clip)
			r.clip(t, at(0), at(1), at(2), at(3), at(4))
		case 'e':
			if k := len(t.save); k > 0 {
				t.clip, t.save = t.save[k-1], t.save[:k-1]
			}
		case 'K': // the frame's corners: a display's own are square, and black behind them
			q, rad := plateOf(0, 0, float64(t.img.Rect.Dx()), float64(t.img.Rect.Dy()), at(0)), int(math.Ceil(at(0)))
			for y := 0; y < t.img.Rect.Dy(); y++ {
				if y == rad && t.img.Rect.Dy() > 2*rad {
					y = t.img.Rect.Dy() - rad
				}
				for x := 0; x < t.img.Rect.Dx(); x++ {
					if x == rad && t.img.Rect.Dx() > 2*rad {
						x = t.img.Rect.Dx() - rad
					}
					if a := uint8(q.covers(x, y)*255 + 0.5); a != 255 {
						p := t.img.Pix[t.img.PixOffset(x, y):]
						p[0], p[1], p[2], p[3] = mul8(p[0], a), mul8(p[1], a), mul8(p[2], a), 255
					}
				}
			}
		case 'g':
			whole := at(4) != 0
			if p := r.group(str(0), kids, int(at(2)), int(at(3))); p != nil {
				if whole {
					copy(t.img.Pix, p.Pix)
				} else {
					t.lay(p, int(at(0)), int(at(1)))
				}
			}
		case 'y':
			if p := r.group(str(0), kids, t.img.Rect.Dx(), t.img.Rect.Dy()); p != nil {
				copy(t.img.Pix, p.Pix)
			}
		}
	}
}

func mul8(a, b uint8) uint8 { v := uint32(a)*uint32(b) + 128; return uint8((v + v>>8) >> 8) }

// rasOver: c over a pixel, covered as much as m says (0..255)
func rasOver(p []uint8, c color.NRGBA, m uint8) {
	a := mul8(c.A, m)
	if a == 0 {
		return
	}
	if a == 255 {
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		return
	}
	k := 255 - a
	p[0] = mul8(c.R, a) + mul8(p[0], k)
	p[1] = mul8(c.G, a) + mul8(p[1], k)
	p[2] = mul8(c.B, a) + mul8(p[2], k)
	p[3] = a + mul8(p[3], k)
}

func (t *rasTarget) rect(x, y, w, h float64, c color.NRGBA, lighten bool) {
	x0, y0, x1, y1 := math.Min(x, x+w), math.Min(y, y+h), math.Max(x, x+w), math.Max(y, y+h)
	q := image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1))).Intersect(t.clip.r)
	for j := q.Min.Y; j < q.Max.Y; j++ {
		if !lighten && t.clip.round == nil {
			t.span(q.Min.X, q.Max.X, j, c)
			continue
		}
		p := t.img.Pix[t.img.PixOffset(q.Min.X, j):]
		for i := 0; i < q.Dx(); i++ {
			px, d := p[i*4:i*4+4:i*4+4], c
			if lighten {
				d.R, d.G, d.B = max(c.R, px[0]), max(c.G, px[1]), max(c.B, px[2])
			}
			rasOver(px, d, t.clip.at(q.Min.X+i, j))
		}
	}
}

// span: the pixels x0 to x1 of row y, in one colour (inside the clip's rectangle)
func (t *rasTarget) span(x0, x1, y int, c color.NRGBA) {
	x0, x1 = max(x0, t.clip.r.Min.X), min(x1, t.clip.r.Max.X)
	if x0 >= x1 || c.A == 0 || y < t.clip.r.Min.Y || y >= t.clip.r.Max.Y {
		return
	}
	o := t.img.PixOffset(x0, y)
	p := t.img.Pix[o : o+(x1-x0)*4]
	if t.clip.round != nil {
		for i := 0; i+3 < len(p); i += 4 {
			rasOver(p[i:i+4:i+4], c, t.clip.at(x0+i/4, y))
		}
		return
	}
	if c.A == 255 {
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		for n := 4; n < len(p); n *= 2 {
			copy(p[n:], p[:n])
		}
		return
	}
	r, g, b, k := mul8(c.R, c.A), mul8(c.G, c.A), mul8(c.B, c.A), 255-c.A
	for i := 0; i+3 < len(p); i += 4 {
		q := p[i : i+4 : i+4]
		q[0], q[1], q[2], q[3] = r+mul8(q[0], k), g+mul8(q[1], k), b+mul8(q[2], k), c.A+mul8(q[3], k)
	}
}

func (c *rasClip) at(x, y int) uint8 {
	k := 1.0
	for i := range c.round {
		k *= c.round[i].covers(x, y)
	}
	return uint8(k*255 + 0.5)
}

func (t *rasTarget) grey(x, y, w, h, pct int) {
	q := image.Rect(x, y, x+w, y+h).Intersect(t.clip.r)
	for j := q.Min.Y; j < q.Max.Y; j++ {
		for i := q.Min.X; i < q.Max.X; i++ {
			p := t.img.Pix[t.img.PixOffset(i, j):]
			g := uint8((int(p[0])*3 + int(p[1])*6 + int(p[2])) / 10 * pct / 100)
			p[0], p[1], p[2], p[3] = g, g, g, 255
		}
	}
}

// lay: a picture over what is there
func (t *rasTarget) lay(s *image.RGBA, x, y int) {
	q := s.Rect.Add(image.Pt(x, y)).Intersect(t.clip.r)
	for j := q.Min.Y; j < q.Max.Y; j++ {
		x0, x1 := q.Min.X, q.Max.X // inside every corner from x0 to x1
		for i := range t.clip.round {
			a, b := t.clip.round[i].whole(j)
			if a >= b {
				a, b = q.Max.X, q.Max.X
			}
			x0, x1 = max(x0, a), min(x1, b)
		}
		d, e := t.img.Pix[t.img.PixOffset(q.Min.X, j):], s.Pix[s.PixOffset(q.Min.X-x, j-y):]
		for i := 0; i < q.Dx()*4; i += 4 {
			p, o := d[i:i+4:i+4], e[i:i+4:i+4]
			a := o[3]
			if a == 0 {
				continue
			}
			if at := q.Min.X + i/4; at < x0 || at >= x1 {
				m := t.clip.at(at, j)
				k := 255 - mul8(a, m)
				p[0], p[1], p[2], p[3] = mul8(o[0], m)+mul8(p[0], k), mul8(o[1], m)+mul8(p[1], k), mul8(o[2], m)+mul8(p[2], k), mul8(o[3], m)+mul8(p[3], k)
				continue
			}
			if a == 255 {
				p[0], p[1], p[2], p[3] = o[0], o[1], o[2], 255
				continue
			}
			k := 255 - a
			p[0], p[1], p[2], p[3] = o[0]+mul8(p[0], k), o[1]+mul8(p[1], k), o[2]+mul8(p[2], k), a+mul8(p[3], k)
		}
	}
}

// ---- shapes ----------------------------------------------------------------------------

// shape: what add draws, covered pixel by pixel, in the colour at gives for each row
func (r *stripRaster) shape(t *rasTarget, x0, y0, x1, y1 float64, add func(v *vector.Rasterizer, dx, dy float32), at func(y float64) color.NRGBA) {
	q := image.Rect(int(math.Floor(x0))-1, int(math.Floor(y0))-1, int(math.Ceil(x1))+1, int(math.Ceil(y1))+1).Intersect(t.clip.r)
	if q.Empty() {
		return
	}
	// (the rasterizer cuts what is left of its edge wrongly for areas to the right of it: a margin holds the whole shape's left side)
	b := image.Rect(int(math.Floor(math.Max(x0, float64(q.Min.X)-64)))-1, q.Min.Y, q.Max.X, q.Max.Y)
	w, h := b.Dx(), b.Dy()
	r.vec.Reset(w, h)
	add(&r.vec, float32(-b.Min.X), float32(-b.Min.Y))
	if cap(r.buf) < w*h {
		r.buf = make([]uint8, w*h)
	}
	m := &image.Alpha{Pix: r.buf[:w*h], Stride: w, Rect: image.Rect(0, 0, w, h)}
	clear(m.Pix)
	r.vec.Draw(m, m.Rect, image.Opaque, image.Point{})
	for y := q.Min.Y; y < q.Max.Y; y++ {
		c := at(float64(y) + 0.5)
		row := m.Pix[(y-b.Min.Y)*w+q.Min.X-b.Min.X:]
		px := t.img.Pix[t.img.PixOffset(q.Min.X, y):]
		for i := 0; i < q.Dx(); i++ {
			a := row[i]
			if a == 0 {
				continue
			}
			if t.clip.round != nil {
				a = mul8(a, t.clip.at(q.Min.X+i, y))
			}
			rasOver(px[i*4:i*4+4:i*4+4], c, a)
		}
	}
}

func rasOne(c color.NRGBA) func(float64) color.NRGBA { return func(float64) color.NRGBA { return c } }

func between(a, b color.NRGBA, k float64) color.NRGBA {
	k = math.Max(0, math.Min(1, k))
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), f(a.A, b.A)}
}

// rasRing: a circle's outline, turning with the clock (rev: against it, for a hole)
func rasRing(v *vector.Rasterizer, cx, cy, rad float32, rev bool) {
	const k = 0.5522848
	c := k * rad
	if rev {
		c = -c
	}
	s := rad
	if rev {
		s = -rad
	}
	v.MoveTo(cx+rad, cy)
	v.CubeTo(cx+rad, cy+c, cx+k*rad, cy+s, cx, cy+s)
	v.CubeTo(cx-k*rad, cy+s, cx-rad, cy+c, cx-rad, cy)
	v.CubeTo(cx-rad, cy-c, cx-k*rad, cy-s, cx, cy-s)
	v.CubeTo(cx+k*rad, cy-s, cx+rad, cy-c, cx+rad, cy)
	v.ClosePath()
}

func (r *stripRaster) dot(t *rasTarget, x, y, rad float64, c color.NRGBA) {
	if !(rad > -0.5) {
		return
	}
	if rad < 0.5 { // less than a pixel across: so much of the pixels it stands on
		for py := math.Floor(y - 1); py <= math.Floor(y+1); py++ {
			for px := math.Floor(x - 1); px <= math.Floor(x+1); px++ {
				if k := rad + 0.5 - math.Hypot(px+0.5-x, py+0.5-y); k > 0 && image.Pt(int(px), int(py)).In(t.clip.r) {
					rasOver(t.img.Pix[t.img.PixOffset(int(px), int(py)):], c, uint8(math.Min(1, k)*255+0.5))
				}
			}
		}
		return
	}
	r.shape(t, x-rad, y-rad, x+rad, y+rad, func(v *vector.Rasterizer, dx, dy float32) {
		rasRing(v, float32(x)+dx, float32(y)+dy, float32(rad), false)
	}, rasOne(c))
}

func (r *stripRaster) arc(t *rasTarget, x, y, rad, a0, sw, width float64, c color.NRGBA) {
	if !(sw > 0) || !(rad >= 0) || !(width > 0) {
		return
	}
	if width < 1 { // (thinner than a pixel: as much fainter)
		c.A = uint8(float64(c.A)*width + 0.5)
		width = 1
	}
	o, in := rad+width/2, math.Max(0, rad-width/2)
	if sw+0.02 >= 2*math.Pi {
		r.shape(t, x-o, y-o, x+o, y+o, func(v *vector.Rasterizer, dx, dy float32) {
			rasRing(v, float32(x)+dx, float32(y)+dy, float32(o), false)
			if in > 0 {
				rasRing(v, float32(x)+dx, float32(y)+dy, float32(in), true)
			}
		}, rasOne(c))
		return
	}
	sw += 0.02
	k := max(2, int(math.Ceil(sw*math.Sqrt(o)*1.6)))
	r.shape(t, x-o, y-o, x+o, y+o, func(v *vector.Rasterizer, dx, dy float32) {
		p := func(a, q float64) (float32, float32) {
			return float32(x+q*math.Cos(a)) + dx, float32(y+q*math.Sin(a)) + dy
		}
		v.MoveTo(p(a0, o))
		for i := 1; i <= k; i++ {
			v.LineTo(p(a0+sw*float64(i)/float64(k), o))
		}
		for i := k; i >= 0; i-- {
			v.LineTo(p(a0+sw*float64(i)/float64(k), in))
		}
		v.ClosePath()
	}, rasOne(c))
}

// stroke: a line through p with round joins; caps: round ends too
func (r *stripRaster) stroke(t *rasTarget, p []float64, width float64, c color.NRGBA, dash float64, caps bool) {
	if !(width > -1) || c.A == 0 || len(p) < 4 {
		return
	}
	if width < 1 {
		k := math.Max(0, width)
		if caps && width < 1 { // (a hairline of Pung's covers half a pixel to each side of itself: hairLine in panel.js)
			k = math.Min(1, width/2+0.5)
		}
		c.A = uint8(float64(c.A)*k + 0.5)
		width = 1
	}
	if dash > 0 {
		for _, q := range dashes(p, dash) {
			r.stroke(t, q, width, c, 0, false)
		}
		return
	}
	h := width / 2
	x0, y0, x1, y1 := p[0], p[1], p[0], p[1]
	for i := 2; i+1 < len(p); i += 2 {
		x0, y0, x1, y1 = math.Min(x0, p[i]), math.Min(y0, p[i+1]), math.Max(x1, p[i]), math.Max(y1, p[i+1])
	}
	r.shape(t, x0-h, y0-h, x1+h, y1+h, func(v *vector.Rasterizer, dx, dy float32) {
		n := len(p) / 2
		for i := 0; i < n; i++ {
			x, y := p[2*i], p[2*i+1]
			if i+1 < n {
				a, b := p[2*i+2]-x, p[2*i+3]-y
				if l := math.Hypot(a, b); l > 1e-6 {
					u, w := float32(-b/l*h), float32(a/l*h)
					X, Y, A, B := float32(x)+dx, float32(y)+dy, float32(x+a)+dx, float32(y+b)+dy
					v.MoveTo(X-u, Y-w)
					v.LineTo(A-u, B-w)
					v.LineTo(A+u, B+w)
					v.LineTo(X+u, Y+w)
					v.ClosePath()
				}
			}
			if i > 0 && i+1 < n { // a join is seen only where the line turns
				a, b, e, f := x-p[2*i-2], y-p[2*i-1], p[2*i+2]-x, p[2*i+3]-y
				if math.Abs(a*f-b*e) <= 0.12*math.Hypot(a, b)*math.Hypot(e, f) && a*e+b*f > 0 {
					continue
				}
			} else if !caps {
				continue
			}
			rasRing(v, float32(x)+dx, float32(y)+dy, float32(h), false)
		}
	}, rasOne(c))
}

// dashes: a line cut into strokes and gaps of the same length
func dashes(p []float64, dash float64) [][]float64 {
	var out [][]float64
	cur, left, on := []float64{p[0], p[1]}, dash, true
	for i := 2; i+1 < len(p); i += 2 {
		x, y := p[i-2], p[i-1]
		l := math.Hypot(p[i]-x, p[i+1]-y)
		if l == 0 {
			continue
		}
		ux, uy := (p[i]-x)/l, (p[i+1]-y)/l
		for l > left {
			x, y, l = x+ux*left, y+uy*left, l-left
			if on {
				out = append(out, append(cur, x, y))
			}
			cur, left, on = []float64{x, y}, dash, !on
		}
		left -= l
		cur = append(cur, p[i], p[i+1])
	}
	if on && len(cur) >= 4 {
		out = append(out, cur)
	}
	return out
}

func (r *stripRaster) curve(t *rasTarget, p []float64, width float64, c color.NRGBA, glow, dash float64) {
	if glow > 0 { // the light around it: the same stroke, wider and fainter
		for _, g := range [][2]float64{{8, 0.05}, {5.2, 0.075}, {3, 0.12}} {
			r.stroke(t, p, width+g[0], color.NRGBA{60, 200, 230, uint8(255*g[1]*glow + 0.5)}, 0, dash <= 0)
		}
	}
	r.stroke(t, p, math.Max(1, width), c, dash, dash <= 0)
}

func (r *stripRaster) area(t *rasTarget, p []float64, base float64, a, b color.NRGBA) {
	if len(p) < 4 {
		return
	}
	x0, x1, top, bot := p[0], p[0], base, base
	for i := 0; i+1 < len(p); i += 2 {
		x0, x1, top, bot = math.Min(x0, p[i]), math.Max(x1, p[i]), math.Min(top, p[i+1]), math.Max(bot, p[i+1])
	}
	at := func(y float64) color.NRGBA {
		if y <= base || bot <= base+0.5 {
			return between(a, b, (y-top)/math.Max(1e-6, base-top))
		}
		return between(b, a, (y-base)/math.Max(1e-6, bot-base))
	}
	// (above and below its middle a wave's fill turns the other way: each side is covered by itself)
	for _, up := range []bool{true, false} {
		if up && top >= base || !up && bot <= base {
			continue
		}
		q := cutAt(p, base, up)
		r.shape(t, x0, top, x1, bot, func(v *vector.Rasterizer, dx, dy float32) {
			v.MoveTo(float32(q[0])+dx, float32(base)+dy)
			for i := 0; i+1 < len(q); i += 2 {
				v.LineTo(float32(q[i])+dx, float32(q[i+1])+dy)
			}
			v.LineTo(float32(q[len(q)-2])+dx, float32(base)+dy)
			v.ClosePath()
		}, at)
	}
}

// cutAt: a curve's part above (or below) the line at base, the rest lying on it
func cutAt(p []float64, base float64, up bool) []float64 {
	in := func(y float64) bool { return up && y <= base || !up && y >= base }
	out := make([]float64, 0, len(p)+8)
	for i := 0; i+1 < len(p); i += 2 {
		if i > 0 && in(p[i-1]) != in(p[i+1]) {
			k := (base - p[i-1]) / (p[i+1] - p[i-1])
			out = append(out, p[i-2]+(p[i]-p[i-2])*k, base)
		}
		if in(p[i+1]) {
			out = append(out, p[i], p[i+1])
		} else {
			out = append(out, p[i], base)
		}
	}
	return out
}

func (r *stripRaster) plate(t *rasTarget, x, y, w, h, rad float64, top, bot, edge color.NRGBA) {
	if !(w > 0) || !(h > 0) {
		return
	}
	o := plateOf(x, y, w, h, rad)
	in := rasPlate{x + 1, y + 1, x + w - 1, y + h - 1, math.Max(0, o.r-1)}
	q := image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+w)), int(math.Ceil(y+h))).Intersect(t.clip.r)
	for j := q.Min.Y; j < q.Max.Y; j++ {
		if top.A > 0 || bot.A > 0 {
			c := top
			if top != bot {
				c = between(top, bot, (float64(j)+0.5-y)/h)
			}
			t.plateRow(&o, nil, q, j, c)
		}
		if edge.A > 0 { // a pixel wide, inside the edge
			t.plateRow(&o, &in, q, j, edge)
		}
	}
}

// plateRow: one row of a plate, less what hole covers
func (t *rasTarget) plateRow(o, hole *rasPlate, q image.Rectangle, y int, c color.NRGBA) {
	a, b := o.whole(y) // solid from a to b
	if hole != nil {   // ... or empty there
		a, b = hole.whole(y)
	}
	if a >= b {
		a, b = q.Max.X, q.Max.X
	}
	a, b = max(a, q.Min.X), min(b, q.Max.X)
	edge := func(x0, x1 int) {
		for x := x0; x < x1; x++ {
			k := o.covers(x, y)
			if hole != nil {
				k -= hole.covers(x, y)
			}
			if k <= 0 {
				continue
			}
			m := uint8(k*255 + 0.5)
			if t.clip.round != nil {
				m = mul8(m, t.clip.at(x, y))
			}
			rasOver(t.img.Pix[t.img.PixOffset(x, y):], c, m)
		}
	}
	edge(q.Min.X, min(a, q.Max.X))
	if hole == nil {
		t.span(a, b, y, c)
	}
	edge(max(b, a), q.Max.X)
}

// clip: from here on only what is inside a plate, and inside what was clipped before
func (r *stripRaster) clip(t *rasTarget, x, y, w, h, rad float64) {
	was := t.clip
	t.clip = rasClip{r: was.r.Intersect(image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+w)), int(math.Ceil(y+h)))),
		round: append(append([]rasPlate(nil), was.round...), plateOf(x, y, w, h, rad))}
}

// text: s from x on (align -1), about x (0) or up to it (1), no wider than w (0: as it is)
func (r *stripRaster) text(t *rasTarget, x, baseline float64, s string, c color.NRGBA, name string, size, spacing float64, align int, w float64) {
	s = strings.ReplaceAll(s, "+-", "±")
	if s == "" || !(size > 0) || c.A == 0 {
		return
	}
	rs, sans := []rune(s), name[0] == 's'
	f := r.face(name, size)
	if f == nil {
		return
	}
	tw := f.width(rs, size, spacing, sans)
	if w > 0 && tw > w+0.5 {
		size *= w / tw
		if f = r.face(name, size); f == nil {
			return
		}
		tw = f.width(rs, size, spacing, sans)
	}
	switch align {
	case 0:
		x -= tw / 2
	case 1:
		x -= tw
	}
	by := int(math.Round(baseline)) // (letters stand on whole rows, as a browser sets them)
	for i, ch := range rs {
		if i > 0 {
			x += spacing + kernOf(rs[i-1], ch, size, sans)
		}
		q := math.Floor(x*4 + 0.5)
		px := int(math.Floor(q / 4))
		g := f.glyph(ch, uint8(int(q)-px*4))
		x += f.advance(ch)
		if g.mask == nil {
			continue
		}
		d := g.mask.Rect.Add(g.at).Add(image.Pt(px, by))
		e := d.Intersect(t.clip.r)
		for j := e.Min.Y; j < e.Max.Y; j++ {
			row := g.mask.Pix[(j-d.Min.Y)*g.mask.Stride+e.Min.X-d.Min.X:]
			p := t.img.Pix[t.img.PixOffset(e.Min.X, j):]
			for k := 0; k < e.Dx(); k++ {
				if a := row[k]; a > 0 {
					if t.clip.round != nil {
						a = mul8(a, t.clip.at(e.Min.X+k, j))
					}
					rasOver(p[k*4:k*4+4:k*4+4], c, a)
				}
			}
		}
	}
}
