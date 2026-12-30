// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"encoding/json"
	"testing"
)

type pausedBackend struct{ fakeBackend }

func (f *pausedBackend) PlayPaused(context.Context, Input) error {
	f.calls = append(f.calls, "play_paused")
	f.paused = true
	return nil
}

func TestPausedDispatchDoesNotFallback(t *testing.T) {
	r := Request{Method: "playback.play_paused", Params: json.RawMessage(`{"location":"/fixture"}`)}
	legacy := &fakeBackend{}
	if _, e := dispatch(context.Background(), legacy, r); e == nil || len(legacy.calls) != 0 {
		t.Fatal("unsupported paused load executed Play")
	}
	backend := &pausedBackend{}
	if _, e := dispatch(context.Background(), backend, r); e != nil || !backend.paused || len(backend.calls) != 1 || backend.calls[0] != "play_paused" {
		t.Fatal(e, backend.calls)
	}
}
