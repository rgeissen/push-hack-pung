// save.js: Save in one press, wherever a page shows an instrument: Pung's own page, the Rack, a plug-in's window
// (src/quicksave.go). Pung decides what a press is, names the sound, says it, and says which buttons follow; the apps of a
// tablet or a phone draw the same (Android: rack/Panel.kt, SavedToast; iPad: PanelView.swift, SavedToast).
//
//   PungSave(n)      the sound of device n kept; what was done stands at the page's foot for nine seconds, or three and a half with no button to press
(() => {
  "use strict";
  let box = null, gone = 0;
  const css = `.psaved { position: fixed; left: 50%; bottom: 14px; transform: translateX(-50%); z-index: 60; display: flex; align-items: center; gap: 6px; box-sizing: border-box;
    max-width: calc(100vw - 24px); min-height: 46px; padding: 6px 7px 6px 18px; border-radius: 23px; background: #17181a; color: #fff; border: 1px solid #ffffff24; box-shadow: 0 6px 28px #0006;
    font: 14px/1.25 -apple-system, "SF Pro Text", "Plus Jakarta Sans", system-ui, sans-serif; }
    .psaved[hidden] { display: none; } .psaved p { margin: 0 6px 0 0; min-width: 0; } .psaved.bad p { color: #ffb36b; margin-right: 11px; }
    .psaved button { min-height: 34px; padding: 0 12px; border: 0; border-radius: 17px; background: none; color: #fff; font: inherit; font-weight: 600; white-space: nowrap; cursor: pointer; }
    .psaved button.strong { background: #ff8a1f; color: #1a0e02; padding: 0 15px; } .psaved button:focus-visible, .psaved input:focus-visible { outline: 2px solid #ff8a1f; outline-offset: 2px; }
    .psaved input { width: 220px; min-width: 0; height: 34px; padding: 0 12px; border: 1px solid #ffffff40; border-radius: 10px; background: #000; color: #fff; font: 16px/1 inherit; font-family: inherit; user-select: text; -webkit-user-select: text; }`;

  function put(...what) {
    if (!box) {
      const st = document.createElement("style"); st.textContent = css; document.head.appendChild(st);
      box = document.createElement("div"); box.className = "psaved"; box.setAttribute("role", "status"); box.setAttribute("aria-live", "polite");
      // (a key pressed in it is its own: a page plays notes with the letters)
      for (const k of ["keydown", "keyup"]) box.addEventListener(k, (e) => { if (e.key === "Escape") hide(); e.stopPropagation(); });
      document.body.appendChild(box);
    }
    clearTimeout(gone);
    box.classList.remove("bad"); box.replaceChildren(...what); box.hidden = false;
  }
  const hide = () => { clearTimeout(gone); if (box) box.hidden = true; };
  const later = (ms) => { clearTimeout(gone); gone = setTimeout(() => { if (box.matches(":focus-within, :hover")) later(ms); else hide(); }, ms); };
  const p = (t) => { const e = document.createElement("p"); e.textContent = t; e.onclick = hide; return e; }; // (a press on the words sends them away)
  const button = (t, f, strong) => { const b = document.createElement("button"); b.type = "button"; b.textContent = t; if (strong) b.className = "strong"; b.onclick = f; return b; };

  async function ask(n, what, body) {
    try { return await (await fetch(`/api/devices/${n}/sounds/${what}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) })).json(); }
    catch (e) { return { ok: false, error: "Pung did not answer." }; }
  }
  let busy = false; // (a double click is one save)
  async function act(n, what, body) {
    if (busy) return;
    busy = true;
    const r = await ask(n, what, body);
    busy = false;
    if (!r.ok) { put(p(r.error || "That sound could not be saved.")); box.classList.add("bad"); later(7000); return; }
    const does = { rename: () => rename(n, r.name), copy: () => act(n, "quicksave", { again: true }), both: () => act(n, "unsave", { both: true }), undo: () => act(n, "unsave") };
    put(p(r.says), ...(r.next || []).filter((x) => does[x.do]).map((x) => button(x.says, does[x.do], x.do === "undo")));
    if (!(r.next || []).length) box.lastChild.style.marginRight = "11px";
    later((r.next || []).length ? 9000 : 3500);
    window.dispatchEvent(new CustomEvent("pung:saved", { detail: { n, name: r.name } }));
  }
  // the name, written where it was said
  function rename(n, was) {
    const i = document.createElement("input"), done = () => { const to = i.value.trim(); if (!to || to === was) hide(); else act(n, "rename", { name: was, to }); };
    i.type = "text"; i.value = was; i.maxLength = 80; i.autocomplete = "off"; i.spellcheck = false; i.setAttribute("aria-label", "The sound's name");
    i.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); done(); } });
    put(i, button("Rename", done, true));
    i.focus(); i.select();
  }
  window.PungSave = (n) => act(n, "quicksave");
})();
