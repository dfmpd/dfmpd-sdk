<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# DFMPD SDK (experimental)

Module: `github.com/dfmpd/dfmpd-sdk`. The published SDK contains the
Playback communication boundary and an experimental multi-capability connector
contract. It uses the Go standard library and has
no dependency on the daemon, its internal packages, or mpv.

`playback` provides wire DTOs, protocol version/capabilities, portable errors,
validation, framing, and a plugin-side stdio server. Implement `Backend` and
call `Serve` with owned stdin/stdout streams and an implementation name.
The executable must exit when Serve returns. stderr is for diagnostics.
Backend contexts/errors are local Go calls; only DTOs cross the wire.
Process launch, supervision, RPC proxy, and Core conversions belong to the host.

`protocol` provides connector v2 initialization/settings, multi-category
capabilities, bounded concurrent handlers and independent request errors.
`media`, `metadata`, and `artwork` provide direct information references and
Metadata/Artwork v1 DTOs and registration helpers. See [connector contract](protocol/README.md).
`source` adds bounded search/browse pages and private playback resolution;
`lyrics` adds versioned chunked documents with independent main/pronunciation/
translation layers. `control` is the separate public daemon client transport
(Call/Watch), used by CLI and MPRIS; it is not a plugin RPC implementation.
The packages are published in `v0.0.0-20261230133754-df96cfdf902a`.
The existing `playback` API and v1
wire behavior below remain unchanged; v2 is not an automatic upgrade of v1.

## Protocol

Experimental version 1 uses newline-delimited JSON-RPC 2.0 envelopes, up to
64 KiB including LF. This restricted profile has no batches, notifications,
or events. It is separate from DFMPD client IPC and mpv JSON IPC.

Requests require `jsonrpc`, a positive decimal string `id`, `method`, object
`params`, and a positive `deadline_unix_ms`. Responses echo the ID and contain
exactly one object `result` or `error`. Initialize with
`plugin.initialize` / `{"protocol_version":1}` before Playback operations.
Capabilities require version 1, kind `playback`, a nonempty name, all six
operations, and `local-file` input support.

Supported methods are `playback.play` (`location`), `playback.pause`,
`playback.resume`, `playback.stop`, `playback.seek` (`seconds`),
`playback.status`, and `plugin.shutdown`. Other operation parameters are empty
objects. Mutations return `{"accepted":true}`; this is acceptance, not proof
of audible playback. Status requires `state`, `idle`, and `paused`; optional
`position_seconds` and `failure` may be absent or null.

Within the supported version, unknown JSON fields are ignored. Missing/null
required fields, wrong types, and invalid values are rejected, including
negative seek positions and unknown state/error codes. False and zero remain
valid values where appropriate. Malformed envelopes terminate the session;
invalid operation parameters return a portable error.

Startup and RPC deadlines are bounded. A timeout or lost reply may leave an
operation's outcome unknown: the host must not automatically replay mutations.
This Playback-v1 PoC has no automatic restart or plugin manager and makes no
stable public SDK promise. The separate connector-v2 packages provide Source.

## Standalone validation

```sh
GOWORK=off go build ./...
GOWORK=off go test ./...
GOWORK=off go list -deps ./...
```

The daemon and first-party plugins pin published SDK
`v0.0.0-20261230133754-df96cfdf902a`; no sibling replace is required.
This module does not use a reverse replace or a workspace dependency
on the daemon. It is an independent Git repository alongside Core/MPV/Navidrome/MPRIS in a
non-Git development root; it is no longer nested under the daemon checkout.

Code extracted from DFMPD remains under AGPL; see the license notice below.

## Optional Playback v1 capabilities in this development version

HTTP input and volume are additive opt-in capabilities. Old Backends and local
inputs remain supported. Input.kind is absent/local-file by default; http must
be advertised. VolumeBackend and InputCapabilities are optional Go interfaces.
Status may report duration_seconds, volume_percent and end_reason. A host checks
capabilities before sending new operations/inputs; no implicit fallback occurs.
These capabilities are included in the pinned public SDK revision.

## Optional daily-use extensions (local development contract)

Playback implementations may implement `playback.PausedBackend` to advertise
`play_paused`. A host must check the capability and must not emulate it by audible
Play followed by Pause. Existing mandatory v1 operations are unchanged.

Source implementations may implement `source.Browser` for `source.children`
(artists/albums/playlists or children of an artist/album/playlist), and
`source.Importer` for `source.import` (one stable public URI to one track).
The host owns queue expansion and validates instance/kind/paging. Neither method
returns a private playback Descriptor; Resolve remains separate and fresh.
Playlist references are now permitted; old `source.browse` behavior is unchanged.
These APIs are available in the pinned public SDK revision.

The local Metadata extension unifies Artwork/Lyrics as advertised Metadata facets,
adds Chapters/Credits/evaluated results and optional original-byte inspection.
Physical artwork/lyrics DTO packages remain for compatibility. See protocol/README.md
and Core/docs/metadata.md for the host resource/adoption policy. All APIs remain experimental; no old Playback method was changed.

The local `setup` extension declares bounded connector account forms (`text`, `url`,
`secret`) and validates field ownership. `protocol.ServeDescribed` optionally serves
one pre-authentication `plugin.describe_setup` exchange without opening a backend.
Normal `Serve`/initialize contracts remain compatible. Configuration writing and
credential storage remain host-owned; no service-specific schema enters the SDK.

## Typed catalog search

Optional Source operations `source.search_catalog` and `source.search_capabilities`
leave legacy track search unchanged. `source.CatalogQuery` selects one of album,
artist, track and playlist, with independent paging for each kind. Text matching
is case-insensitive `contains` or explicit `glob` (`*` and `?`, other characters
literal). `CatalogFilters` contains conjunctive typed conditions for BPM ranges,
release/original release years, label, file format, release medium, genre and
contributor/role. Filter strings use case-insensitive exact matching; a person
and role must match the same credit. Unknown filter keys and invalid ranges are
rejected. Providers must reject unsupported conditions, never silently ignore
one. Capability declarations describe evaluable fields, not complete tag coverage.
Missing values do not satisfy a condition.

Pages carry `index_id`, `indexed_at`, matched `total`, `offset`, `next_offset`, and
`items` (reference, metadata, attributes). An offset above zero requires the same
index ID. Hosts verify instance/kind and page consistency. Snapshot expiration
must produce an error; clients restart the search, rather than mix generations.
`refresh` is allowed only for a first page without an index ID. Source-owned
snapshots do not imply an atomic snapshot of the upstream server, a permanent
Core library index, saved searches or playlist mutation support. No credentials,
file paths or delivery URLs belong in catalog attributes.

## License

DFMPD-authored software in this repository is licensed under the
GNU Affero General Public License, version 3 or (at your option) any later
version (`AGPL-3.0-or-later`). See [LICENSE](LICENSE) for the version 3 text.

Third-party software and materials retain their own licenses. Running an
external program does not relicense it under this repository's license.

New standalone documentation is intended to use
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) and must carry
an explicit license notice. This policy does not retroactively relicense
existing documentation; files without a separate notice retain this
repository's existing license. Source code and code examples remain under
`AGPL-3.0-or-later` unless explicitly stated otherwise.
