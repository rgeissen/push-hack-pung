// lit.js: an instrument's picture (screens/<id>/<name>.png) on a light page. Every one has another beside it, drawn for a
// light page (<name>-light.png: scripts/draw-shots.py), its faceplate light with it (the owner, 2026-12-22: "if we draw
// pictures in light we should also use light themed faceplates"); where the player keeps the original faceplates (Appearance,
// on a Pung's own page: "pung.faceplates"), the picture has them too (<name>-original.png). The page's pictures are turned here, all of them, whoever wrote them into it and whenever the page goes
// from one to the other: the page's own choice (data-theme), else the system's. In the head, so a picture is turned before
// it is asked for. Used by Pung's own page and by pung.live's (build.py writes it into each).
(() => {
  "use strict";
  const root = document.documentElement, sys = window.matchMedia("(prefers-color-scheme: light)");
  const light = () => { const t = root.getAttribute("data-theme"); return t === "light" || (t !== "dark" && sys.matches); };
  const made = () => { try { return localStorage.getItem("pung.faceplates") === "original"; } catch (e) { return false; } };
  const PIC = /(^|\/)screens\/[^/]+\/[^/?]+\.png(\?|$)/;
  function turn(i) {
    const s = i.getAttribute("src") || "";
    if (!PIC.test(s)) return;
    const to = s.replace(/(-light|-original)?\.png(?=\?|$)/, light() && !i.closest("[data-dark], .lx-stage") ? (made() ? "-original.png" : "-light.png") : ".png"); // (places that are dark on every page)
    if (to !== s) i.setAttribute("src", to);
  }
  const all = () => document.querySelectorAll('img[src*="screens/"]').forEach(turn);
  new MutationObserver((ms) => {
    for (const m of ms) {
      if (m.type === "attributes") { if (m.target === root) all(); else if (m.target.tagName === "IMG") turn(m.target); continue; }
      m.addedNodes.forEach((n) => { if (n.tagName === "IMG") turn(n); else if (n.querySelectorAll) n.querySelectorAll('img[src*="screens/"]').forEach(turn); });
    }
  }).observe(root, { childList: true, subtree: true, attributes: true, attributeFilter: ["src", "data-theme"] });
  sys.addEventListener("change", all);
  addEventListener("pung:plates", all);
  addEventListener("storage", (e) => { if (e.key === "pung.faceplates") all(); });
  all();
})();
