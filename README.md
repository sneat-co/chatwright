# Chatwright Cloud

`github.com/chatwright/cloud` is Chatwright's closed, operated-services
layer — the commercial boundary recorded in
[decision 0007](https://github.com/chatwright/chatwright/blob/main/spec/decisions/0007-open-local-stack-closed-cloud.md)
("Apache-2.0 local stack with optional commercial Cloud services"). Everything
required for local development (Runtime, CLI, Platform Emulators, Playground,
Studio) is open source; this repo holds the operated-service implementations
that sit on top, which may remain proprietary. This repository is **private**
and unlicensed for external use.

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

### Testing

```
go build ./...
go vet ./...
go test -race ./...
```

Tests use [`dalgo2memory`](https://github.com/dal-go/dalgo/tree/main/adapters/dalgo2memory)
directly (a strict in-memory dalgo database) — this module has no dependency
on the Sneat-Go host or any Sneat-specific package.
