// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"math"
	"testing"
)

type provider struct{ wrong bool }

func (p provider) List(_ context.Context, r media.Reference) (Listing, error) {
	return Listing{Subject: r, Items: []Item{{"opaque", "front"}}}, nil
}
func (p provider) Read(_ context.Context, q Read) (Chunk, error) {
	if p.wrong {
		q.Offset++
	}
	return Chunk{ID: q.ID, Offset: q.Offset, Total: MaxImage, MIME: "image/png", Data: bytes.Repeat([]byte{1}, q.Limit)}, nil
}
func TestBoundedImageTransfer(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		b := &protocol.Backend{}
		Register(b, provider{wrong})
		q := Read{ID: "opaque", Offset: 0, Limit: MaxChunk}
		raw, _ := json.Marshal(q)
		v, e := b.Handlers["artwork.read"](t.Context(), raw)
		if (e != nil) != wrong {
			t.Fatal(e)
		}
		if !wrong {
			frame, e := protocol.Frame(v)
			if e != nil || len(frame) > protocol.MaxFrame {
				t.Fatal(len(frame), e)
			}
		}
	}
	for _, q := range []Read{{"x", 0, 0}, {"x", -1, 1}, {"x", 0, MaxChunk + 1}, {"x", MaxImage + 1, 1}} {
		b, _ := json.Marshal(q)
		var got Read
		if protocol.Decode(b, &got) == nil {
			t.Fatal("invalid image read", q)
		}
	}
	for _, c := range []Chunk{{ID: "x", Total: 1, MIME: "text/html", Data: []byte{1}}, {ID: "x", Total: MaxImage + 1, MIME: "image/png", Data: []byte{1}}, {ID: "x", Total: 1, MIME: "image/png", Data: []byte{1, 2}}, {ID: "x", Total: 1, MIME: "image/png", Data: []byte{}}, {ID: "x", Offset: math.MaxInt64, Total: 1, MIME: "image/png", Data: []byte{1}}} {
		b, _ := json.Marshal(c)
		var got Chunk
		if protocol.Decode(b, &got) == nil {
			t.Fatal("invalid image chunk", c)
		}
	}
}
