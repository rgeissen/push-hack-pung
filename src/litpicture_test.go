package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A picture is turned here as a strip is in the page: the same colours out of the same (panel.js's own function run,
// where the machine has node).
func TestTheLightIsTheSameHereAndThere(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node here")
	}
	js, err := os.ReadFile("web/panel.js")
	if err != nil {
		t.Fatal(err)
	}
	i, j := strings.Index(string(js), "  const LIT = ["), strings.Index(string(js), "  function replayer(faces) {")
	if i < 0 || j < i {
		t.Fatal("panel.js has no LIT and litColour before its replayer")
	}
	in := []uint32{0, 0xffffff, 0x101418, 0x808080, 0xb3101d, 0x3cc8e6, 0xff8a1f, 0x132c57, 0x4a2a16, 0x35ff70, 0x7f3aff, 0xe6d9b0, 0x262a30}
	list, _ := json.Marshal(in)
	out, err := exec.Command(node, "-e", string(js[i:j])+"\nconsole.log(JSON.stringify("+string(list)+".map((c)=>litColour(c,false))))").Output()
	if err != nil {
		t.Fatal(err)
	}
	var there []uint32
	if json.Unmarshal(out, &there) != nil || len(there) != len(in) {
		t.Fatalf("%s", out)
	}
	for k, c := range in {
		r, g, b := litRGB(uint8(c>>16), uint8(c>>8), uint8(c))
		if here := uint32(r)<<16 | uint32(g)<<8 | uint32(b); here != there[k] {
			t.Errorf("#%06x: #%06x here, #%06x in the page", c, here, there[k])
		}
	}
}

func TestAPictureOnALightPage(t *testing.T) {
	of := func(c color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 960, 160))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
		var b bytes.Buffer
		png.Encode(&b, img) //nolint:errcheck
		return b.Bytes()
	}
	raw, ok := litPicture(of(color.NRGBA{12, 13, 15, 255}), false)
	if !ok {
		t.Fatal("a dark picture was not turned")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(400, 80).RGBA(); r>>8 < 225 {
		t.Errorf("its ground is %d", r>>8)
	}
	if _, ok := litPicture(of(color.NRGBA{194, 196, 192, 255}), false); ok {
		t.Error("a silver plate was turned")
	}
	if _, ok := litPicture(of(color.NRGBA{12, 13, 15, 255}), true); ok {
		t.Error("one its maker keeps was turned")
	}
}

// Each step of a frame is drawn in its own colour, whatever the one before it left on the canvas; and on a light page the
// colours are turned, but for a ground of its own, and a faceplate's where the player has them as designed.
func TestEveryStepHasItsOwnColour(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node here")
	}
	const script = `
const fs = require("fs"), said = [];
globalThis.window = globalThis; globalThis.CanvasRenderingContext2D = function () {}; CanvasRenderingContext2D.prototype.letterSpacing = "";
const ctx = new Proxy({ fillStyle: "", stack: [] }, { get(o, k) {
  if (k === "fillRect") return () => said.push(o.fillStyle);
  if (k === "fill") return () => 0;
  if (k === "save") return () => o.stack.push(o.fillStyle);
  if (k === "restore") return () => { o.fillStyle = o.stack.pop(); };
  if (k === "createLinearGradient") return () => ({ addColorStop() {} });
  if (k === "measureText") return () => ({ width: 5 });
  return k in o ? o[k] : () => 0;
} });
eval(fs.readFileSync("web/panel.js", "utf8"));
const dark = 0x1a1a1eff, hot = 0xffad3dff, r = ["r", 0, 0, 10, 10, dark];
const look = (ops, light, plates) => { said.length = 0; const R = window.PungPanel.replayer({ look: "strip", faces: {}, paths: {} }); R.light(light, plates); R.frame(ctx, { ops }, 1, 960, 160); return said.slice(); };
const out = {};
for (const [k, o] of Object.entries({ plate: ["R", 0, 0, 9, 9, 2, hot, hot, 0], area: ["A", [0, 0, 5, 5, 9, 0], 9, hot, hot], curve: ["P", [0, 0, 5, 5], 2, hot, 0, 0], text: ["T", 0, 9, "x", hot, 8, 500, "s", 0, -1, 0], corners: ["K", 5] })) { const s = look([r, o, r], false); out[k] = s[0] === s[1] && s.length === 2; }
const of = (kind, plates) => { const s = look([r, ["O", kind], r, ["O", 0], r], true, plates), d = look([r], false)[0]; return [s[0] !== d, s[1] !== d, s[2] !== d].map(Number).join(""); };
out["its own"] = of(1, true) === "101"; out["a faceplate as designed"] = of(2, false) === "101"; out["a faceplate light too"] = of(2, true) === "111";
console.log(JSON.stringify(out));`
	raw, err := exec.Command(node, "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	var got map[string]bool
	if json.Unmarshal(raw, &got) != nil || len(got) != 8 {
		t.Fatalf("%s", raw)
	}
	for k, ok := range got {
		if !ok {
			t.Errorf("%s: not in its colours", k)
		}
	}
}
