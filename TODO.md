# SDK progress

- [x] Preserve Playback v1 and add optional HTTP input/volume capabilities.
- [x] Add connector v2, concurrent bounded requests, private settings and category capabilities.
- [x] Define Metadata/Artwork direct lookup and bounded image transfer.
- [x] Define Source search/browse/private resolution and chunked Lyrics documents.
- [x] Provide separate public daemon control Call/Watch transport.
- [x] Keep daemon/internal and provider implementation dependencies out of SDK.
- [x] Publish the new SDK when authorized; pin dependent modules and remove development replace directives. (SDK公開済み。利用側の依存固定・独立検証も完了。)
- [ ] Review schema/version stability after more independent providers.
- [ ] Consider explicit connector cancellation messages; current early cancellation can retire a session after its grace.

## Daily-use optional contracts

- [x] Playback capability-checked paused loading without changing mandatory Backend.
- [x] Source hierarchy/Playlist references and stable URI import interfaces/validation.
- [x] Bounded collection import caller deadline (35 seconds).
- [x] Publish reviewed SDK revision and remove sibling-module replaces in consumers. (SDK公開済み。利用側の依存固定・独立検証も完了。)
- [x] Metadata umbrella facet registration, optional bounded inspection query, Chapters/Credits and evaluated semantics.
- [x] Parallel lyric layers/agents and exact UTF-8 karaoke document validation.
- [ ] Automatic cross-service candidate matching and Identification remain future work.

## 公開SDK依存と文書再編（2026-12-30）

- [x] SDK `v0.0.0-20261230133754-df96cfdf902a` の公開を確認。利用側6モジュールからローカルreplaceを除去。
- [x] 隣接SDKなしの各利用側一時コピーでtest・race・vet・buildを確認。
- [x] 利用側の依存固定と人向け文書の再編を完了。
- 人向け文書はWebsiteで目的別に再編。厳密な型・通信契約と過去の検証記録は各リポジトリへ残す。

## Typed catalog search (2026-12-31)

- [x] Optional per-kind search/capabilities, typed filters and snapshot pagination.
- [x] Preserve legacy Source search; validate offsets, kinds, attributes and unknown filters.
- [ ] Saved-query persistence, OR/NOT expressions and cross-provider indexing.
