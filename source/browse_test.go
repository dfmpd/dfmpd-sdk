// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"encoding/json"
	"testing"
)

func TestBrowseContract(t *testing.T) {
	valid := `{"instance_id":"home","collection":"playlists","offset":0,"limit":20,"future":true}`
	var q BrowseQuery
	if e := json.Unmarshal([]byte(valid), &q); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{
		`{"instance_id":"home","collection":"invalid","offset":0,"limit":20}`,
		`{"instance_id":"home","collection":"albums","offset":0,"limit":0}`,
		`{"instance_id":"home","parent":{"instance_id":"other","kind":"album","id":"one"},"offset":0,"limit":20}`,
		`{"instance_id":"home","offset":0,"limit":20}`,
	} {
		if e := json.Unmarshal([]byte(bad), &q); e == nil {
			t.Fatal("accepted invalid browse query")
		}
	}
}
