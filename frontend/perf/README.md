# Canvas performance harness

- `npm run perf` — mounts `Canvas.vue` (cards stubbed) at 100 / 500 / 1000 nodes
  and measures mount time, cards mounted, DOM size, and per-step cost of drag,
  pan and zoom (including an autosave-equivalent deep watcher). Writes
  `perf/results/<PERF_LABEL>.json` (default label `current`).
- `npm run perf:fixture -- 500 out.sql.garden.json` — writes a stress canvas to
  import into the real app (canvas menu → *Import nodes from .sql.garden.json…*)
  for FPS profiling in Safari Web Inspector (Wails uses WKWebView on macOS).

happy-dom numbers are relative: compare runs on the same machine, not across machines.

Baselines: `baseline-main.json` (before the Dec 2026 dependency refresh),
`baseline-main-deps.json` (after).
