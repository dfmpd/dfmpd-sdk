<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# Experimental connector protocol v2

This contract is independent of `playback` v1, daemon client IPC, and mpv IPC.
Playback v1 is unchanged. There is no implicit protocol downgrade or retry.
This is a local, same-host protocol, not an authenticated remote interface.

## Session and wire

One configured instance owns one session, which may expose several categories.
The host launches an explicitly configured executable. stdin/stdout carry only
UTF-8 newline-delimited JSON-RPC 2.0 objects. No batches, notifications, or events
are supported. A frame including LF is at most 65536 bytes. Both peers reject
duplicate JSON keys, missing/null required fields, invalid types, and malformed
envelopes. Unknown additive fields are accepted in a supported protocol version.

Requests require `jsonrpc`, a positive canonical decimal string `id`, `method`,
object `params`, and positive `deadline_unix_ms`. IDs increase within a session;
responses may arrive in any order. A response echoes its ID and contains exactly
one object `result` or `error`. Unknown/duplicate response IDs retire the session.
IDs have no meaning across sessions. No request is automatically sent twice.

The first request is `plugin.initialize`:

```json
{"protocol_version":2,"settings":{"server":"https://example.invalid"}}
```

`settings` is a required object already parsed by ConfigLang (or supplied by the
host's embedding caller). It is instance-private; it must not be copied into
public state, capabilities, error strings, logs, or command-line arguments.
The backend validates implementation-specific settings. Factory contexts bound
initialization only; a backend must not use that context as its session lifetime.

Example initialization result:

```json
{"protocol_version":2,"name":"example-connector","categories":{"metadata":{"version":1,"operations":["get","artwork_list","artwork_read"]}}}
```

Category versions are separate from envelope version. The host validates the
configured implementation name and required category versions. It may ignore
unused categories, but must not use an unknown category version. Categories are
not necessarily separate processes. The `plugin` namespace is reserved.

The server's `Backend` registers handlers for exactly its declared operations.
`plugin.shutdown` takes `{}`, stops admission, drains in-flight handlers within
its deadline, and acknowledges acceptance. Backend Close runs once during server
cleanup. Acknowledgement alone does not prove process exit or cleanup success;
the host must collect the child. The executable must exit when `Serve` returns.

## Limits, ordering, cancellation

| Limit | Initial value |
|---|---|
| Initialization | 5 seconds |
| Operation | 10 seconds, or earlier caller deadline |
| Simultaneous handlers / host admissions / operation requests | 8 each |
| Shutdown control request | One reserved slot, even at operation capacity |
| Excess admission | `busy`; no unbounded worker queue |
| Cooperative cancellation grace on server | 1 second |
| Host response grace after local cancellation | 2 seconds |
| Shutdown / backend cleanup | 3 seconds each |
| Response write | 3 seconds |

Deadlines use the same host's wall clock; they are not remote clock negotiation
or hard real-time guarantees. An already expired request does not start work.
There is no cancellation message in this version. A caller's early cancellation
returns locally; the remote handler still has its transmitted deadline. If a
reply does not arrive during the host grace, the session is retired. Thus early
cancellation may retire otherwise cooperative long requests. This limitation is
explicit rather than claiming guaranteed request-only cancellation.

Cooperative operation timeouts return an error without retiring other categories.
An uncooperative handler causes server termination after its grace. Go cannot
forcibly stop an arbitrary goroutine; process isolation is the final boundary.
Handlers must support concurrent calls and serialize their own conflicting work.
After cancellation Close must tolerate any handler that has not yet stopped.

Partial/interrupted writes, malformed responses, EOF, or process failure retire
the session and release waiters. A timed-out reply is discarded by ID; no later
request can inherit it. A missing reply eventually retires the session. A
mutation may already have executed when its reply is lost: outcome remains
unknown and no automatic retry is allowed, for reads or writes.

Errors use JSON-RPC `-32000` with `data:{code,message}`. Portable codes are
`invalid_input`, `not_found`, `unsupported`, `unauthorized`, `unavailable`, `busy`,
`timed_out`, `canceled`. A provider error is request-local, even `unavailable`;
transport/session health is separate. Nonportable Go errors are replaced with a
generic message. Providers are responsible for sanitizing explicitly portable
messages. Raw HTTP errors/URLs may contain credentials and must not be exposed.

## Information categories v1

`media.Reference` requires `instance_id`, `kind`, `id`. Kinds initially supported
are track, album, artist, recording, release, playlist. These are direct provider references,
not queue identities, stream URLs, credentials, or cross-provider matches.
The host checks the configured instance and response subject. ID formats remain
opaque. A provider observation does not automatically replace adopted metadata.
The host assigns observation provenance, rather than trusting a provider-supplied
instance name. Matching/search/adoption policies belong to the host, not registration helpers.

- `metadata.get`: `{subject:Reference}` -> metadata Document. Optional fields
  include title, artists, album, duration_seconds, and typed external IDs.
  Missing information remains absent; duration zero is valid, negative is not.
- `metadata.artwork_list` (legacy `artwork.list`): `{subject:Reference}` -> `{subject,items:[{id,role}]}`. Up to
  32 items; roles front/back/artist/other. An empty list is `[]`, not null.
- `metadata.artwork_read` (legacy `artwork.read`): `{id,offset,limit}` -> `{id,offset,total,mime,data}`. Data uses
  JSON base64 encoding. Offset and total are bytes. A read is at most 32768 bytes;
  an image at most 16 MiB. MIME is initially image/jpeg or image/png.

Artwork IDs bind immutable representations in the current session. Every chunk
has the same total and MIME; a host assembling an image must verify consistency
and decode/validate dimensions before adoption. Expired IDs return `not_found`;
providers must not silently change the image between chunks. EOF may return
empty bytes only at offset==total. This package implements transfer contracts,
not an image cache, HTTP server, image decoder, or public client API.

## Build and compatibility

Use GOWORK=off for test/race/vet/build. The SDK imports neither daemon internals
nor mpv and adds no dependencies. Existing `playback.Serve` and all v1 wire DTOs
remain unchanged. Platform-specific process supervision and Core conversions
belong to the host, not this SDK. These APIs remain experimental.

## Source and Lyrics category v1 additions

`source.search` and `source.browse` take instance_id/query/offset/limit (limit
1..50) and return items/offset/next_offset. Each item has a Reference and Metadata
Document. A provider may shorten a page to respect the frame budget. No playback
location appears in discovery results. `source.resolve` takes a subject and
returns a PRIVATE Descriptor (subject/kind/location/optional headers/metadata).
HTTP(S) and local-file are initial delivery kinds; future kinds require explicit
capability/version design. Descriptors are not a public client or queue schema.

`lyrics.get` takes subject/document_id?/offset/limit, and returns an immutable
subject/document_id/offset/total/data chunk. Limits are 32768 bytes per read and
2 MiB per document. Use the first returned document_id and subject for all later
chunks. Expired documents return not_found. The assembled Document contains
subject/enhanced/layers; main, pronunciation and translation are independent
layers with language/synced/offset_ms/lines/optional cue_lines/agents. Cue offsets
are inclusive UTF-8 byte positions into the exact CueLine.value. Positive offset
means display earlier. No text normalization or inferred line alignment occurs.

The `control` package is separate: it implements public daemon client Call/Watch
and carries no plugin-specific DTOs. Player event subscriptions use that client
contract, not this plugin protocol's absent event channel.

Optional Source operations `children` and `import` are advertised only by
implementations of the corresponding source interfaces. `children` accepts either
collection=artists|albums|playlists or parent={instance_id,kind,id}, plus
instance_id/offset/limit. `import` accepts instance_id/uri and returns a single
track Item. Public identity and private Resolve input remain separate.
Optional Playback operation `play_paused` accepts the ordinary Input, but the
implementation must load it paused before audio output can start. No host fallback
through play+pause is permitted. Hosts/old plugins continue to negotiate operations.

## Metadata facet migration and original-byte inspection

Current first-party connectors advertise artwork/lyrics as Metadata operations:
`metadata.artwork_list`, `metadata.artwork_read`, `metadata.lyrics_get`. Their DTOs
and limits are unchanged. `metadata.Unify` performs this explicit registration
migration, without duplicate advertised categories. Earlier examples with artwork
categories describe legacy peers; Core explicitly bridges legacy requirements
only when equivalent version-1 Metadata operations are present.

`source.inspect {subject}` optionally returns the existing private Descriptor DTO
for original-file inspection, separately from playback Resolve. The host converts
it into a one-use, context-bound loopback prefix resource. Only the trusted
inspector receives `metadata.inspect {subject,resource_url,max_bytes}`. No original
URL/header/path/credentials are passed; max_bytes is at most 16 MiB. Inspectors
must verify subject equality and never return resource URLs in public metadata.

Metadata Document adds optional `chapters` (128 maximum), `credits` (64 maximum)
and `evaluated` facets. Chapter start_seconds is required, finite/nonnegative and
strictly increasing; optional ends must follow starts and not overlap. Zero start
is valid. Evaluated facets distinguish supported-empty from unsupported.
The host owns priority/provenance/adoption/cache; this SDK does not silently merge
providers or identify a recording from titles. Playback v1 remains unchanged.

Lyrics Document now validates parallel layers, per-layer agents and exact inclusive
UTF-8 byte ranges. main/pronunciation/translation can have independent line counts;
normalization must not alter text before applying cue offsets.

## Optional account setup descriptor (local development)

`plugin.describe_setup` may be the first and only request, with `params.version=1`.
`ServeDescribed` returns a `setup.Descriptor` and exits without invoking the backend
factory. Hosts check identity/version/field bounds. This does not change Connector
v2 initialization or grant setup scripts/configuration-file access. Unsupported
peers close the descriptor exchange; hosts must not infer default schemas.
See the sibling Core docs/setup-flow.md for the public setup and persistence API.
