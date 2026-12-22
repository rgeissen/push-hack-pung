// macos/window-check.js: run inside the window's page by macos/window-check.py (the test host's script).
// It waits for the first frames, counts the frames of three seconds, drags the second control up by 50
// points as a pointer does, and answers what it saw.
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const st = () => (window.pungWindow && pungWindow.stats) || window.pungWindow || {}; // (the page's window: a handle, its counts in stats)
for (let i = 0; i < 40 && !(st().frames > 0); i++) await wait(250);
if (!window.pungWindow) return JSON.stringify({ error: "the window's page did not start", url: location.href, say: (document.getElementById("say") || {}).textContent });
const c = document.querySelector(".pstrip canvas") || document.getElementById("panel"), box = c.getBoundingClientRect(), k = box.width / 960; // (the first strip of the page)
const snap = () => ({ frames: st().frames, drawn: st().drawn });
await wait(1500);
const a = snap(); await wait(3000); const b = snap();
// a drag on the second control, as a pointer does it: 50 points up, 20 detents
const ev = (type, gx, y, buttons) => c.dispatchEvent(new PointerEvent(type, { pointerId: 1, bubbles: true, cancelable: true, clientX: box.left + gx * k, clientY: box.top + y, button: 0, buttons, detail: 1 }));
ev("pointerdown", 180, 120 * k, 1);
for (let i = 1; i <= 10; i++) { ev("pointermove", 180, 120 * k - i * 5, 1); await wait(30); }
ev("pointerup", 180, 120 * k - 50, 0);
await wait(1800);
return JSON.stringify({ host: !!(window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.device), url: location.pathname,
  inner: [innerWidth, innerHeight, devicePixelRatio], canvas: [c.width, c.height], hidden: document.hidden,
  frames_a_second: (b.frames - a.frames) / 3, draws_a_second: (b.drawn - a.drawn) / 3, sent: st().sent, errors: st().errors, say: document.getElementById("say").textContent });
