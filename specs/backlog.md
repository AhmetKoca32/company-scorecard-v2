# Backlog — deferred findings

Findings triaged as **defer**: real, but fixed later by decision (`workflows/feature-development.md`,
step 7) — a human's, or `auto` by the Approvals rule (a Low/Info finding still reported after
fix-2 lands here with `Deferred by: auto`). Nothing lands here without that decision; noise is rejected in the triage record, not parked here.

- A criterion moved out at the ship gate (R-08, `→ moved to B-<n>`) lands here too, by the
  human's ship decision; the entry names the spec and criterion.
- One entry per finding, newest last. Delete the entry in the commit of the work that closes it.
- An entry that grows into new behavior becomes a spec (`specs/active/`), not a fix.

<!-- Format (labels stay English):
- **B-<n>** — <finding, one line> — Source: spec <NNNN>, review round <n> (<file:line>) — Severity: <…>
  — Recommendation: <the reviewer's action> — Deferred by: <name, or auto>, <YYYY-MM-DD>, <why>
  A decision deferred at bootstrap (its REPORT) uses Source: bootstrap <YYYY-MM-DD>.
-->

- **B-1** — `scripts/check` and `scripts/doctor` fail to parse under macOS `/bin/sh` (bash 3.2): `syntax error near unexpected token ';;'` (scripts/check:69, scripts/doctor:211); they run under `dash` — Source: bootstrap 2026-12-20 — Severity: Low (local only; CI on Ubuntu is not affected)
  — Recommendation: run `dash ./scripts/check` and `dash ./scripts/doctor` locally; do not patch the ANEW scripts (it would conflict with `/upgrade`); report it upstream and drop the workaround when a release fixes it — Deferred by: Ahmet KOCA, 2026-12-20, a local workaround exists and patching the scripts would complicate upgrades
