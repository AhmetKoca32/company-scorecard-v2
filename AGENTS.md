# AGENTS.md — Project Rules

> **Şirket Karnesi (Company Scorecard):** KOBİ'ler için teklif → iş → gelir planı → tahsilat → hedef zincirini tek karnede
> gösteren çok kiracılı SaaS. Go 1.24 modüler monolit · React/TS · PostgreSQL 16 · Redis 7. Alan tanımı: `docs/domain.md`.

## Operating mode

**Mode: lite** — bootstrap sets `lite` or `strict` (`workflows/README.md`); every workflow honors its gates.
**Approvals: auto** — after the human approves the spec, plan approval and triage follow the independent reviewer's
recommendation; ship, a Critical finding and a sensitive area stay human; `human` restores four human gates (ANEW-0013).
**Start work** with `/new-feature` in lite (it chains the segments and asks at each human gate) or with
`/analyze` in strict (one segment per role). Segment commands always stop (`workflows/segments.md`).
Each job runs in its own worktree, at most two at a time: `docs/working-rules.md`, section 5.
Once the plan approval is committed the agent stops, in every flow; BUILD starts in a new session unless the human says to go on.
`docs/working-rules.md` replaces ANEW text on two points only: the session boundary after plan approval, and which breaks a
later VERIFY round repeats; never the invariant rules, a gate or `docs/testing.md`.
**Language: chat=tr · docs=tr** — protocol fields stay English (`docs/conventions.md`).

## Invariant rules (these survive bootstrap — never delete or weaken them)

1. **No spec, no code.** Every piece of work starts as a spec in `specs/active/` (from `specs/TEMPLATE.md`).
2. **Plan before build.** The plan is approved before any code is written — by a human, or under `Approvals: auto` by the recorded result of an independent plan check.
3. **The producer never verifies its own work.** Review and QA run in a separate session or a read-only subagent, working from files (diff + spec), never from the builder's chat.
4. **Evidence over claims.** "Done" requires `scripts/check` green and every acceptance criterion mapped to proof. Never claim completion without showing evidence.
5. **Tests are protected.** Weakening asserts, deleting or skipping tests to get to green is forbidden — always.
6. **Proposal rule.** Every question, option, or finding comes with your own recommendation and rationale. Nothing is applied without approval: the human's, or the recorded `auto` decision where the Approvals rule allows it.
7. **Shipped specs are immutable.** Files under `specs/done/` are never edited.
8. **Uncertainty is surfaced, not assumed.** On ambiguity or a docs/code conflict: stop and use the matching recovery ramp (`prompts/recovery/`).

## Where things live

| What | Where |
|---|---|
| Architecture · domain · conventions | `docs/architecture.md` · `docs/domain.md` · `docs/conventions.md` |
| Testing · security · git rules | `docs/testing.md` · `docs/security.md` · `docs/git.md` |
| Project working rules (sessions, breaks, model levels, parallel work) | `docs/working-rules.md` |
| Decisions (ADRs) · roles · every command | `docs/decisions/` · `docs/roles/` · `docs/commands.md` |
| Specs · plans · backlog | `specs/active/` · `specs/plans/` · `specs/done/` · `specs/backlog.md` |
| Processes · prompts · recovery ramps | `workflows/` · `prompts/` · `prompts/recovery/` |
| The single verification command | `scripts/check` |
