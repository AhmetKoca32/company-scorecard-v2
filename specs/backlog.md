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

<!-- B-2 … B-10: the nine open questions of docs/domain-brief-v2.pdf, section 12. Until decided, the rules in docs/domain.md
     (BR-1 … BR-11) apply. A spec that touches one of them stops and asks the human (AGENTS.md rule 8). -->
- **B-2** — Basis of realization: v1 is cash-based (actual = collection, BR-7); do service firms that need an accrual basis (right to bill) need it as a setting? — Source: bootstrap 2026-12-20 — Severity: Medium (sensitive area: money and target chain)
  — Recommendation: keep cash basis for v1 and decide when a pilot firm asks; the setting would change BR-7 and invariant I-3 — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-3** — Month close lock: may a past month be edited or locked? v1 is free editing plus EventLog (BR-9); the pilot feedback decides — Source: bootstrap 2026-12-20 — Severity: Medium (sensitive area: money and target chain)
  — Recommendation: keep BR-9 and measure how often past months are edited during the pilot before designing a lock — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-4** — Partial collection: is a revenue line split in two, or is it marked partially collected? — Source: bootstrap 2026-12-20 — Severity: Medium (sensitive area: money and target chain)
  — Recommendation: decide in the spec of the revenue-line slice; splitting the line keeps one line = one status and the sum invariant I-5 testable — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-5** — Target metrics: v1 targets only collected revenue; when do new job count, margin and collection rate targets arrive? — Source: bootstrap 2026-12-20 — Severity: Low (sensitive area: money and target chain)
  — Recommendation: decide in the spec of the scorecard slice; the Target entity already carries a metric field, so adding a metric does not change the data model — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-6** — Jobs spanning years and contract term: what is the horizon of the target projection (12 months, end of contract)? — Source: bootstrap 2026-12-20 — Severity: Low (sensitive area: money and target chain)
  — Recommendation: decide in the spec of the projection slice; the brief's scorecard flow (section 4, flow D) shows a 3 month projection ahead, which is the starting point — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-7** — Pricing: per organization or per user? The segment is coming from Excel, so the entry price should be low — Source: bootstrap 2026-12-20 — Severity: Low (a sales decision, not an engineering one)
  — Recommendation: leave to the product owner; no code depends on it before billing exists (out of scope for v1) — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-8** — VAT presentation: some SMEs think in gross amounts; is showing gross a setting? Amounts are net of VAT in v1 (BR-10) — Source: bootstrap 2026-12-20 — Severity: Low (sensitive area: money and target chain)
  — Recommendation: keep net of VAT in v1; if a display setting is added, it is presentation only and storage stays net — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-9** — Legal value of the public approval: it is not an e-signature; it must be tied to the contract terms as an order confirmation — a legal and sales decision — Source: bootstrap 2026-12-20 — Severity: High (sensitive area: public quote link)
  — Recommendation: get legal advice before the public approval slice is built; until then the approval page must not claim legal effect — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-10** — Rate limit thresholds and token lifetime: defaults (21 days, per-IP and per-token limits) are calibrated in the pilot; an aggressive limit may block a legitimate customer — Source: bootstrap 2026-12-20 — Severity: Medium (sensitive area: public quote link)
  — Recommendation: ship the defaults as configuration (docs/security.md) and calibrate with the k6 scenario and pilot data before raising or lowering them — Deferred by: Ahmet KOCA, 2026-12-20, none of the nine open questions of the domain brief (section 12) blocks the walking skeleton; each is decided by the spec that first touches it
- **B-11** — ANEW `scripts/selftest` cannot pass in a project with a configured `scripts/check.conf`: its pre-push fixtures copy the real conf and run `ci check` without a `go.mod` (6 of 1035 fail, `CHECK FAILED at step: vet`); it runs whenever `.github`, `docs`, `scripts` or `.gitignore` change — Source: spec 0001 build 2026-12-20 — Severity: Medium (the `doctor` CI job, required on `main`, went red)
  — Recommendation: the `doctor` job runs `./scripts/ci doctor` only; report upstream that selftest fixtures must write their own check.conf, and restore `doctor selftest` when a release fixes it — Deferred by: Ahmet KOCA, 2026-12-20, accepted the recommendation at the 0001 build handoff
- **B-12** — `scripts/residue` reports `RESIDUE FOUND` on macOS: Spotlight (`mdworker_shared`) and `CGPDFService` workers, children of launchd, are counted as check's orphans; check's own processes and containers leave nothing — Source: spec 0001 build 2026-12-20 — Severity: Low (local macOS only)
  — Recommendation: treat residue on macOS as informational when every survivor is a launchd-parented system service and `docker ps -a -q` is unchanged; report upstream; do not patch the ANEW script — Deferred by: Ahmet KOCA, 2026-12-20, accepted the recommendation at the 0001 build handoff
- **B-13** — Architecture test covers rules 1-5 of `docs/architecture.md` only; rules 6 (`scorecard` calls no writing command), 7 (`web/` imports no backend) and the "own domain and own ports only" half of rule 2 are not tested — Source: spec 0001 review round 1 (L-3) 2026-12-20 — Severity: Low (no module content exists yet)
  — Recommendation: add each rule in the first spec that creates the code it constrains; until then `docs/architecture.md` states which rules the test covers — Deferred by: Ahmet KOCA, 2026-12-20, accepted the reviewer's recommendation
- **B-14** — `config.Load` builds the listen address from the raw `API_PORT` string, so `+80` or `08080` give an invalid address — Source: spec 0001 review round 1 (I-1) 2026-12-20 — Severity: Low (`main` is wired now, so an invalid address makes `run()` exit with the Listen error; nothing worse)
  — Recommendation: use `":"+strconv.Itoa(port)`; fold it into the fix that wires `main` only if it costs nothing, else the first spec that reads the port — Deferred by: Ahmet KOCA, 2026-12-20, accepted the reviewer's recommendation
- **B-15** — The Go format step (`git ls-files -co --exclude-standard "*.go" | xargs gofmt -l`) can pass silently: a `.go` file name with a space is split by `xargs` and goes unchecked, and a `gofmt` error is ignored by `test -z` — Source: spec 0001 review round 2 (F-1) 2026-12-20 — Severity: Low (no such file name exists)
  — Recommendation: use `git ls-files -z … | xargs -0 gofmt -l` and fail on gofmt's error output too, in the first change that touches the fmt step — Deferred by: Ahmet KOCA, 2026-12-20, accepted the reviewer's recommendation
- **B-16** — `cmd/api` `run()` has no automated test: signal shutdown and the `db.Open` error path rely on a manual proof in the 0001 plan (readiness itself is covered by `TestIntegrationReadyz`) — Source: spec 0001 review round 2 (F-3) 2026-12-20 — Severity: Low
  — Recommendation: add a small process test in the first spec that changes `cmd/api` — Deferred by: Ahmet KOCA, 2026-12-20, accepted the reviewer's recommendation
