package main

// winfaces.go: Pung's value faces as it measures and draws them, for a
// device's window (web/panel.js, replayer): each glyph's outline and each
// face's advances. A recorded frame says where a text begins; the window
// puts every glyph where Pung's own face puts it, in the font Pung has (the
// Go faces, or the ones core's text package was given: its source()).
//
//   GET /api/window/faces

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// faceFile: the font file core's text package draws a weight from (its
// source(), face.go: a local folder's file where there is one, else Go's)
func faceFile(bold bool) []byte {
	name, def := "HelveticaNeueThin.otf", goregular.TTF
	if bold {
		name, def = "HelveticaNeueMedium.otf", gobold.TTF
	}
	if dir := os.Getenv("PUSHAPP_STYLED_FONT_DIR"); dir != "" {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return b
		}
	}
	return def
}

// glyphOutlines: the printable ASCII glyphs of a font as paths in font
// units (y down), and the font's units per em
func glyphOutlines(ttf []byte) ([]string, int, error) {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		return nil, 0, err
	}
	var buf sfnt.Buffer
	em := f.UnitsPerEm()
	out := make([]string, 0, 95)
	for c := 32; c < 127; c++ {
		idx, _ := f.GlyphIndex(&buf, rune(c))
		segs, err := f.LoadGlyph(&buf, idx, fixed.Int26_6(em), nil)
		if err != nil {
			return nil, 0, err
		}
		var b strings.Builder
		for _, s := range segs {
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				fmt.Fprintf(&b, "M%d %d", s.Args[0].X, s.Args[0].Y)
			case sfnt.SegmentOpLineTo:
				fmt.Fprintf(&b, "L%d %d", s.Args[0].X, s.Args[0].Y)
			case sfnt.SegmentOpQuadTo:
				fmt.Fprintf(&b, "Q%d %d %d %d", s.Args[0].X, s.Args[0].Y, s.Args[1].X, s.Args[1].Y)
			case sfnt.SegmentOpCubeTo:
				fmt.Fprintf(&b, "C%d %d %d %d %d %d", s.Args[0].X, s.Args[0].Y, s.Args[1].X, s.Args[1].Y, s.Args[2].X, s.Args[2].Y)
			}
		}
		out = append(out, b.String())
	}
	return out, int(em), nil
}

var (
	winFacesOnce sync.Once
	winFacesJSON []byte
)

// windowFaces: the faces as JSON, made once
func windowFaces() []byte {
	winFacesOnce.Do(func() {
		initFaces()
		reg, em, err := glyphOutlines(faceFile(false))
		if err != nil {
			winFacesJSON = []byte(`{"ok":false}`)
			return
		}
		bold, emB, err := glyphOutlines(faceFile(true))
		if err != nil {
			bold, emB = reg, em
		}
		face := func(f font.Face, size float64, fontName string) map[string]any {
			adv := make([]int, 0, 95)
			kern := map[string]int{}
			for c := 32; c < 127; c++ {
				a, _ := f.GlyphAdvance(rune(c))
				adv = append(adv, int(a))
				for d := 32; d < 127; d++ {
					if k := f.Kern(rune(c), rune(d)); k != 0 {
						kern[string(rune(c))+string(rune(d))] = int(k)
					}
				}
			}
			return map[string]any{"size": size, "font": fontName, "adv": adv, "kern": kern}
		}
		// (the bold font's outlines are scaled to the regular one's em where the two differ)
		scale := float64(em) / float64(emB)
		winFacesJSON, _ = json.Marshal(map[string]any{"ok": true, "em": em, "look": windowLook(),
			"paths": map[string]any{"r": reg, "b": bold},
			"faces": map[string]any{
				"16":  face(faceValue, 16, "r"),
				"13":  face(faceSmall, 13, "r"),
				"28":  face(faceBig, 28, "r"),
				"-15": face(faceName, 15*scale, "b"),
			}})
	})
	return winFacesJSON
}

func (h *Host) windowFacesRoute(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/window/faces", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(windowFaces()) //nolint:errcheck
	})
}
