// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"context"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"testing"
)

func TestDetailsRequiredFieldsAndTimeline(t *testing.T) {
	for _, details := range []string{`[{"title":"missing start"}]`, `[{"start_seconds":-1}]`, `[{"start_seconds":1},{"start_seconds":1}]`, `[{"start_seconds":0,"end_seconds":4},{"start_seconds":3}]`} {
		raw := []byte(`{"subject":{"instance_id":"source","kind":"track","id":"id"},"chapters":` + details + `}`)
		var d Document
		if protocol.Decode(raw, &d) == nil {
			t.Fatal("invalid chapter set accepted")
		}
	}
	var d Document
	if protocol.Decode([]byte(`{"subject":{"instance_id":"source","kind":"track","id":"id"},"chapters":[{"start_seconds":0,"future":true}],"evaluated":["chapters"]}`), &d) != nil {
		t.Fatal("valid additive fields rejected")
	}
}
func TestInspectionRejectsOriginalURLs(t *testing.T) {
	for _, url := range []string{"https://source.invalid/audio?token=secret", "file:///music.flac", "http://127.0.0.1:1234/token?auth=private", "http://user@127.0.0.1:1234/token", "http://localhost:1234/token"} {
		raw, _ := json.Marshal(Inspection{media.Reference{InstanceID: "source", Kind: "track", ID: "id"}, url, 1024})
		var q Inspection
		if protocol.Decode(raw, &q) == nil {
			t.Fatal("non-host resource accepted")
		}
	}
}
func TestUnifyPreservesHandlersWithoutDuplicateCategories(t *testing.T) {
	called := false
	b := &protocol.Backend{Categories: map[string]protocol.Capability{"metadata": {Version: 1, Operations: []string{"get"}}, "artwork": {Version: 1, Operations: []string{"list", "read"}}, "lyrics": {Version: 1, Operations: []string{"get"}}}, Handlers: map[string]protocol.Handler{}}
	b.Handlers["artwork.list"] = func(_ context.Context, _ json.RawMessage) (any, error) { called = true; return nil, nil }
	b.Handlers["artwork.read"] = b.Handlers["artwork.list"]
	b.Handlers["lyrics.get"] = b.Handlers["artwork.list"]
	Unify(b)
	Unify(b)
	if len(b.Categories) != 1 || b.Handlers["artwork.list"] != nil || b.Handlers["metadata.lyrics_get"] == nil {
		t.Fatal("migration invalid")
	}
	_, _ = b.Handlers["metadata.artwork_list"](t.Context(), nil)
	if !called {
		t.Fatal("handler lost")
	}
}
