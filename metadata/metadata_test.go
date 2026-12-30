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

type provider struct{ wrong bool }

func (p provider) Get(_ context.Context, r media.Reference) (Document, error) {
	if p.wrong {
		r.ID = "other"
	}
	return Document{Subject: r, Title: "曲名", Artists: []string{"歌手"}}, nil
}
func TestDirectLookupAndSubjectValidation(t *testing.T) {
	ref := media.Reference{InstanceID: "home", Kind: "track", ID: "opaque"}
	raw, _ := json.Marshal(Query{ref})
	for _, wrong := range []bool{false, true} {
		b := &protocol.Backend{}
		Register(b, provider{wrong})
		v, e := b.Handlers["metadata.get"](t.Context(), raw)
		if (e != nil) != wrong {
			t.Fatal(v, e)
		}
	}
	for _, raw := range []string{`{}`, `{"subject":null}`, `{"subject":{"instance_id":"home","kind":"track"}}`, `{"subject":{"instance_id":"home","kind":"invalid","id":"x"}}`, `{"subject":{"instance_id":"home","kind":"track","id":"x"},"duration_seconds":-1}`} {
		var d Document
		if protocol.Decode([]byte(raw), &d) == nil {
			t.Fatalf("invalid document accepted: %s", raw)
		}
	}
	var d Document
	if e := protocol.Decode([]byte(`{"subject":{"instance_id":"home","kind":"track","id":"x"},"duration_seconds":0,"future":false}`), &d); e != nil || d.DurationSeconds == nil || *d.DurationSeconds != 0 {
		t.Fatal(d, e)
	}
}
