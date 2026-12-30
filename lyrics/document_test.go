// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package lyrics

import (
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/media"
	"testing"
)

func TestParallelLayersAndUTF8Karaoke(t *testing.T) {
	original := Document{Subject: media.Reference{InstanceID: "source", Kind: "track", ID: "fixture"}, Enhanced: true, Layers: []Layer{
		{Kind: "main", Language: "ja", Synced: true, Lines: []Line{{Value: "音声"}}, Agents: []Agent{{ID: "v1", Name: "one"}, {ID: "v2", Name: "two"}}, CueLines: []CueLine{{Index: 0, Value: "音声", Agent: "v2", Cues: []Cue{{Start: 0, End: 100, ByteStart: 0, ByteEnd: 2}, {Start: 100, End: 200, ByteStart: 3, ByteEnd: 5}}}}},
		{Kind: "pronunciation", Language: "ja", Lines: []Line{{Value: "おんせい"}}},
		{Kind: "translation", Language: "en", Lines: []Line{{Value: "voice"}, {Value: "independent second line"}}},
	}}
	raw, e := json.Marshal(original)
	if e != nil {
		t.Fatal(e)
	}
	var got Document
	if e = json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	if len(got.Layers) != 3 || got.Layers[1].Lines[0].Value != "おんせい" || len(got.Layers[2].Lines) != 2 || got.Layers[0].CueLines[0].Agent != "v2" {
		t.Fatal("parallel information lost")
	}
	original.Layers[0].CueLines[0].Cues[0].ByteEnd = 1
	raw, _ = json.Marshal(original)
	if json.Unmarshal(raw, &got) == nil {
		t.Fatal("split UTF-8 cue accepted")
	}
}
