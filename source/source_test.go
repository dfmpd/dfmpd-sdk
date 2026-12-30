// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"testing"
)

func TestBoundaryValidation(t *testing.T) {
	for _, raw := range []string{`{}`, `{"instance_id":"home","query":"q","offset":-1,"limit":20}`, `{"instance_id":"home","query":"q","offset":0,"limit":51}`, `{"instance_id":null,"query":"q","offset":0,"limit":1}`} {
		var q Query
		if protocol.Decode([]byte(raw), &q) == nil {
			t.Fatal("invalid query accepted")
		}
	}
	var q Query
	if e := protocol.Decode([]byte(`{"instance_id":"home","query":"","offset":0,"limit":1}`), &q); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"items":null,"offset":0}`, `{"items":[],"offset":0,"next_offset":0}`, `{"items":[{"reference":{"instance_id":"a","kind":"track","id":"x"},"metadata":{"subject":{"instance_id":"b","kind":"track","id":"x"}}}],"offset":0}`} {
		var p Page
		if protocol.Decode([]byte(raw), &p) == nil {
			t.Fatal("invalid page accepted")
		}
	}
}
