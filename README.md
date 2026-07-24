# Chatwright Cloud

`github.com/sneat-co/chatwright` is Chatwright's closed, operated-services
layer — the commercial boundary recorded in
[decision 0007](https://github.com/chatwright/chatwright/blob/main/spec/decisions/0007-open-local-stack-closed-cloud.md)
("Apache-2.0 local stack with optional commercial Cloud services"). Everything
required for local development (Runtime, CLI, Platform Emulators, Playground,
Studio) is open source; this repo holds the operated-service implementations
that sit on top, which may remain proprietary. This repository is **private**
and unlicensed for external use.

## Package layout

| Package | Responsibility |
| --- | --- |
| `plans` | Subscription plan enum, per-plan quota config (`PlanQuotas`, the single source of truth), `PlanResolver` (space → plan, default Free), manual provisioning (`SetPlan`). |
| `quota` | `Check` (allow/deny against a plan's quota) and `Metadata` (the `{feature, used, limit, plan}` block), plus the `LimitError` → HTTP 402 wire mapping. Enforces nothing on its own — callers (e.g. `recordings`) invoke it. |
| `recordings` | Chatwright Cloud's first Cloud Run capability (see below); the first (and so far only) `quota`-gated feature. |

Both `plans` and `recordings` accept their storage dependency as a narrow
interface with a `dalgo`-backed default implementation
(`plans.NewDalgoStore`, `recordings.NewDalgoStore`), and both follow the
`dto4<module>`/`const4<module>` package-per-concern split — see
`plans/dto4plans`, `plans/const4plans`, `recordings/dto4recordings`,
`recordings/const4recordings`.

## Subscription plans and quota enforcement

Billing is **deferred** (chatwright/backstage `strategy/pricing.md`,
"Proposed plans v1"): a space's plan is **manually provisioned**, not
purchased. There is no self-serve upgrade flow, no Stripe integration, and
no pricing/checkout surface in this repo. To move a space onto a paid plan,
an operator calls `plans.SetPlan(ctx, store, spaceID, plans.Pro)` (or `Team`
/ `Company` / `Business` / `Enterprise`) directly against a `plans.PlanStore`
wired over the production database — e.g. from a one-off script or a future
internal admin tool. A space with no plan record defaults to `plans.Free`
(`plans.NewStoreResolver`).

Chatwright plans are **bundled with the Sneat.work subscription** — there is
no separate Chatwright SKU; a space's plan tracks whatever tier its
Sneat.work subscription is on.

**Published tiers:** Free, Pro, Team and Company are published today;
Business and Enterprise are defined in `plans.PlanQuotas` but not yet
published (custom/sales-led only).

**Lifetime rule:** a Team-Lifetime purchase deducts the Team subscription
cost from any future plan the space moves to. This is a billing-layer
concern — **documented here only**; this repo has no billing code and does
not implement it.

### Plan tiers and quotas

`plans.PlanQuotas` is the **single config block** every quota check reads —
change a number there and it takes effect everywhere. Current numbers
(founder-adjustable; see chatwright/backstage `strategy/pricing.md`,
"Proposed plans v1", "SETTLED ladder v2", founder-settled 2026-07-24):

| Feature | Free | Pro | Team | Company | Business | Enterprise |
| --- | --- | --- | --- | --- | --- | --- |
| `recordings.saved` | 10 | 200 | 1,000 | 2,000 | 5,000 | Unlimited |
| `recordings.composed` | 5 | 50 | 200 | 500 | 1,000 | Unlimited |
| `team.members` (per team) | 5 | 5 | 10 | 10 | 25 | Unlimited |
| `team.maxTeams` | 1 | 1 | 1 | 10 | 20 | Unlimited |
| `ai.hostedTurnsMonthly` | 100 | 1,000 | 2,500 | 5,000 | 10,000 | Unlimited |

`plans.Unlimited` (`-1`) is the sentinel for "no cap". Pro has Free's exact
team structure (1 team, 5 members) — it raises usage quotas only, it is not
a bigger team.

Hosted AI turns are a **per-tier monthly allowance**; purchasable AI-credit
top-ups beyond that allowance are a planned addition — the credits model
itself is not built yet, this repo only reserves the concept.

### What's enforced today

| Feature | Status |
| --- | --- |
| `recordings.saved` | **Enforced** — `recordings.Service.SaveRecording` calls `quota.Check` before every save. |
| `recordings.composed` | Defined, **not enforced**: every recording saved through this repo's current slice counts against `recordings.saved` regardless of provenance (Composer output isn't distinguished yet) — see the `TODO(composed-split)` comment in `recordings.Service.SaveRecording`. |
| `team.members` | Defined, **not enforced**: no membership-management surface exists in this repo yet. |
| `team.maxTeams` | Defined, **not enforced**: team creation/management lives Sneat-side, not in this repo. |
| `ai.hostedTurnsMonthly` | Defined, **not enforced**: no hosted-AI endpoint exists in this repo yet. |

### Boundary rules (non-negotiable)

From chatwright/backstage `strategy/pricing.md`'s Principle and "Proposed
plans v1" sections:

- **Limits apply only to operated Cloud value.** Download-to-disk is always
  free and unlimited; BYOK (bring-your-own-key) AI-testing is unlimited on
  every plan. Nothing in the local stack (CLI, Runtime, Studio, Playground,
  Player, Composer) is ever gated by this package.
- **Every limit message offers the free local path in the same breath — the
  gate sells, never traps.** This repo's wire contract (below) only carries
  the structured facts (`feature`, `used`, `limit`, `plan`, `upgradeUrl`) a
  client needs to render both the quiet counter and the upgrade gate; the
  "or download this recording to disk, free forever" copy is a client-side
  concern that must always accompany a `limit_reached` response.

### Wire contract

Every quota-gated endpoint follows this contract so every client renders
counters and gates the same way:

**On success**, the response body carries a `"quota"` block:

```json
{
  "feature": "recordings.saved",
  "used": 3,
  "limit": 10,
  "plan": "free"
}
```

`limit` is `-1` (`plans.Unlimited`) for a plan/feature with no cap; clients
should omit the "of N" suffix in that case.

**At the limit**, the endpoint returns HTTP `402 Payment Required` with:

```json
{
  "code": "limit_reached",
  "feature": "recordings.saved",
  "used": 10,
  "limit": 10,
  "plan": "free",
  "upgradeUrl": "https://chatwright.dev/pricing"
}
```

See `quota.Metadata`, `quota.LimitError` and `quota.WriteLimitError`.

### Deferred / not built here

- **Billing/Stripe.** Plans are manually provisioned; no checkout, no
  webhooks, no invoicing.
- **The composed/saved split.** `recordings.composed` is defined but every
  save counts against `recordings.saved` until saved recordings carry a
  Composer-provenance field.
- **Team membership management.** `team.members` and `team.maxTeams` are
  defined but not enforced — no membership or team-creation surface exists
  in this repo.
- **Hosted AI-testing.** `ai.hostedTurnsMonthly` is defined but not
  enforced — no hosted-AI endpoint exists in this repo yet, and the
  AI-credit top-up model referenced above isn't built.

## First feature: recordings

The `recordings` package implements Chatwright Cloud's first Cloud Run
capability: saving a Chatwright recording (a run-bundle JSON document — see
https://chatwright.dev/formats/run-bundle/v1, owned by `chatwright.dev/sdk`)
into the saving user's space, and listing/reading a space's saved recordings.

**Storage direction (founder direction, 2026-07-23):** a saved recording
lands in the saving user's **personal space** first. Sharing a recording into
a **team space** (the Sneat.work/Sneat.team pillar) is the next slice, not
built here — `PersonalSpaceResolver` is the only space-selection seam this
package exposes today, and every write goes through it.

### Design boundary: opaque bundle

This package treats a run bundle as an **opaque JSON document**. It never
parses or validates the full `chatwright.dev/sdk` wire schema — only:

- the document is valid JSON;
- its `"format"` field starts with `recordings.FormatPrefix`
  (`https://chatwright.dev/formats/run-bundle/v1`);
- it is under the size caps below.

Everything else (title, platform) is read defensively from the two places the
v1 schema could plausibly carry them (`metadata.title` — not in the v1 schema
today, kept for forward-compatibility; `runs[0].platform` — is in the v1
schema). A bundle missing either just gets a default (`"Untitled recording"`)
or an empty platform. The full document is stored and returned byte-for-byte;
this package's `Read` boundary is deliberately shallow so it never needs to
track the sdk's schema.

### Storage cap decision

A recording is stored as a single document
(`spaces/{spaceID}/ext/chatwright/recordings/{id}` in the Sneat-Go host's
Firestore-backed dalgo database). Firestore caps a single document at
1,048,576 bytes (1 MiB) including every field, so the *real* limit this slice
can honor is well under the 2 MiB "don't even try to parse this" ceiling
(`MaxUploadBytes`) a save request is rejected at outright.

`MaxStoredBundleBytes` (900 KiB) is the actual accepted cap: it leaves
headroom for the small metadata fields stored alongside the blob and for
Firestore's own per-document encoding overhead. A recording between 900 KiB
and 2 MiB is valid JSON in the right format and still gets a clear
`ErrRecordingExceedsStorage` rejection rather than being silently truncated,
compressed, or split. **Splitting a large recording across documents, or
moving the blob to external object storage (e.g. GCS) for recordings over
this cap, is tracked as follow-up work — this slice is honest about not doing
it yet rather than attempting something undertested.**

### Wiring contract

This package accepts every ambient dependency as a narrow interface so it
stays host-agnostic:

| Interface               | Responsibility                                               |
| ------------------------ | ------------------------------------------------------------ |
| `UserIdentity`            | verify a bearer token → user id                               |
| `SpaceAccess`             | is a user a member of a space (list/get)                     |
| `PersonalSpaceResolver`   | resolve a user's personal space id (save)                    |
| `RecordingStore`          | persist/read/list recordings (`NewDalgoStore` ships a [dalgo](https://github.com/dal-go/dalgo)-backed implementation) |
| `QuotaGate`               | gate `recordings.saved` against a space's plan and build the response's `"quota"` block (`quota.Service` implements this, wired over a `plans.PlanResolver`) — see "Subscription plans and quota enforcement" above |

The Sneat-Go host (`github.com/sneat-co/sneat-go`) wires these over Firebase
auth and its Firestore-backed dalgo database — see its
`pkg/modules/chatwright` package. `Handler.Register` mounts onto a plain
`*http.ServeMux`, so a host owns its own HTTP routing, method allow-lists and
CORS.

### Endpoints (as wired by the Sneat-Go host)

```
POST /v0/api4chatwright/save-recording                   — save into the caller's personal space (auth required)
GET  /v0/api4chatwright/list-recordings?spaceID=...       — metadata only, members of spaceID
GET  /v0/api4chatwright/get-recording?spaceID=...&id=...  — full bundle, members of spaceID
```

`list-recordings` never returns bundle bodies — only
`dto4recordings.RecordingSummary` metadata.

`save-recording` and `list-recordings` both carry the `"quota"` block from
the wire contract above (`save-recording` also returns HTTP `402` with the
`limit_reached` body once the space is at its `recordings.saved` limit);
`get-recording` does not — see "Subscription plans and quota enforcement".

### Testing

```
go build ./...
go vet ./...
go test -race ./...
```

Tests use [`dalgo2memory`](https://github.com/dal-go/dalgo/tree/main/adapters/dalgo2memory)
directly (a strict in-memory dalgo database) — this module has no dependency
on the Sneat-Go host or any Sneat-specific package.
