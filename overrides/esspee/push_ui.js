// Esspee (James Draper): 48 performance effects on the dm-404 models, which approximate a Roland
// SP-404MKII. The module has no screen or colours of its own (on a Move it is drawn in one colour), so
// its pages wear the sampler it imitates: a black panel, white legends, black knobs with a white line.
//
// Nothing else here, on purpose. Esspee's controls are control_1 .. control_6, and what each one is
// (its name, its range, whether it is a switch, how many there are) changes with the effect chosen
// (src/models/module.cpp: chain_params and ui_hierarchy are built from the current effect). A screen
// file's names (push.short) and readings (push.display) are asked once per key and value, with no word
// of the effect, so neither can follow it: what makes every effect named and reachable is Pung reading
// the module's parameters again when its effect changes (see the hand-back of 2026-12-18).
push.theme({ ground: "#161616", panel: "#262626", ink: "#f2f2f2", dim: "#a6a6a6", rule: "#4a4a4a",
             faint: "#262626", accent: "#e6e6e6", knob: "pointer" });
