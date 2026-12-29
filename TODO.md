# SDK progress

- [x] Preserve Playback v1 and add optional HTTP input/volume capabilities.
- [x] Add connector v2, concurrent bounded requests, private settings and category capabilities.
- [x] Define Metadata/Artwork direct lookup and bounded image transfer.
- [x] Define Source search/browse/private resolution and chunked Lyrics documents.
- [x] Provide separate public daemon control Call/Watch transport.
- [x] Keep daemon/internal and provider implementation dependencies out of SDK.
- [ ] Publish the new SDK when authorized; pin dependent modules and remove development replace directives.
- [ ] Review schema/version stability after more independent providers.
- [ ] Consider explicit connector cancellation messages; current early cancellation can retire a session after its grace.

## Daily-use optional contracts

- [x] Playback capability-checked paused loading without changing mandatory Backend.
- [x] Source hierarchy/Playlist references and stable URI import interfaces/validation.
- [x] Bounded collection import caller deadline (35 seconds).
- [ ] Publish reviewed SDK revision and remove sibling-module replaces in consumers.
- [x] Metadata umbrella facet registration, optional bounded inspection query, Chapters/Credits and evaluated semantics.
- [x] Parallel lyric layers/agents and exact UTF-8 karaoke document validation.
- [ ] Automatic cross-service candidate matching and Identification remain future work.
