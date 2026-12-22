/* scopes.js: Local and Global, the same switch in Modules, Stacks and Presets
 * (the owner, 2026-11-30: "on the deployment web pages we should have a switch
 * for Local and Global in Modules, Stacks and Presets - in the Global you can
 * then bring the objects into the Local through selecting different
 * hierarchies").
 *
 * One sentence holds the whole page: THREE KINDS OF THING, TWO SCOPES, ONE
 * VERB. Local is yours and plays; Global is every player who shares; bringing
 * a thing in moves it from one to the other - and if you leave the network it
 * goes back to sleep (netdormant.go), which is the same idea said backwards.
 *
 * Local means ALL OF YOURS, not only this deployment (the owner, 2026-11-30):
 * your own Pungs keep each other in step, so a thing you have is a thing you
 * have everywhere, and what is not on THIS one yet says so.
 *
 * The finder (network.js) is one element, moved into whichever Global half is
 * being looked at, with its kind fixed by the section it is in. One at a time,
 * because one section is shown at a time.
 */
(function () {
  const $ = (id) => document.getElementById(id);

  // what each scope is, said where the switch is
  const SAYS = {
    mod: ["What is installed on your Pungs and plays.",
      "Every instrument in the network. Bring one in and it is installed here."],
    stk: ["The stacks your Pungs keep.",
      "Every stack players share. Bring one in and this deployment keeps it."],
    lib: ["Every preset of yours, by instrument and bank.",
      "Every preset and collection players share. Bring in one, a whole bank or a collection."],
  };
  // (the Pung app on Android: its instruments come with it, all of them)
  if (document.documentElement.dataset.kind === "android") SAYS.mod[1] = "Every instrument in the network. Those in the app play here.";
  const KIND = { mod: "module", stk: "stack", lib: "preset" };
  const S = { mod: "global", stk: "local", lib: "local" };

  // the finder, made once from its template and moved where it is wanted
  let finder = null;
  function theFinder() {
    if (finder) return finder;
    const t = $("nb-template");
    if (!t) return null;
    finder = t.content.firstElementChild.cloneNode(true);
    // (its own code finds it by id, so it is in the page from the start)
    const holder = document.createElement("div");
    holder.id = "nb-holder";
    holder.hidden = true;
    document.body.appendChild(holder);
    holder.appendChild(finder);
    return finder;
  }

  function set(of, scope) {
    S[of] = scope;
    const local = scope === "local";
    document.querySelectorAll(`[data-of="${of}"]`).forEach((b) =>
      b.setAttribute("aria-pressed", String(b.dataset.scope === scope)));
    const says = $(of + "-scope-says");
    if (says) says.textContent = SAYS[of][local ? 0 : 1];
    try { localStorage.setItem("pung.scope." + of, scope); } catch (e) { /* this visit only */ }

    if (of === "mod") { // Modules keeps its own page; the scope is what it shows
      window.dispatchEvent(new CustomEvent("pung:scope", { detail: { of, scope } }));
      return;
    }
    const lo = $(of === "lib" ? "lib-local" : "stk-local");
    const gl = $(of === "lib" ? "lib-global" : "stk-global");
    if (lo) lo.hidden = !local;
    if (gl) gl.hidden = local;
    const f = theFinder();
    if (!f) return;
    if (local) {
      const holder = $("nb-holder");
      if (holder && f.parentElement !== holder) holder.appendChild(f);
      return;
    }
    gl.appendChild(f);
    f.hidden = false;
    if (window.PungFinder) PungFinder.mount(KIND[of]);
  }

  function wire() {
    document.querySelectorAll("[data-scope]").forEach((b) => (b.onclick = () => set(b.dataset.of, b.dataset.scope)));
    for (const of in S) {
      let was = null;
      try { was = localStorage.getItem("pung.scope." + of); } catch (e) { /* none */ }
      set(of, was === "global" || was === "local" ? was : S[of]);
    }
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire);
  else wire();
})();
