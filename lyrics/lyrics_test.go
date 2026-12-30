// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package lyrics

import (
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"testing"
)

func TestDocumentRangeValidation(t *testing.T) {
	for _, raw := range []string{`{}`, `{"subject":{"instance_id":"home","kind":"track","id":"x"},"offset":1,"limit":20}`, `{"subject":{"instance_id":"home","kind":"track","id":"x"},"offset":0,"limit":32769}`} {
		var q Query
		if protocol.Decode([]byte(raw), &q) == nil {
			t.Fatal("invalid lyrics query accepted")
		}
	}
	for _, raw := range []string{`{"subject":{"instance_id":"home","kind":"track","id":"x"},"document_id":"d","offset":0,"total":1,"data":""}`, `{"subject":{"instance_id":"home","kind":"track","id":"x"},"document_id":"d","offset":0,"total":1,"data":"YWI="}`} {
		var q Chunk
		if protocol.Decode([]byte(raw), &q) == nil {
			t.Fatal("invalid lyrics chunk accepted")
		}
	}
}
