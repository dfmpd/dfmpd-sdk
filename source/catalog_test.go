// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"encoding/json"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"slices"
	"testing"
)

func TestCatalogConditionsAndValidation(t *testing.T) {
	raw := `{"instance_id":"home","query":"音*?","kind":"track","match":"glob","filters":{"bpm_min":120,"bpm_max":140,"format":"FLAC","year_min":2010,"label":"Label","contributor":"Singer","role":"performer"},"offset":0,"limit":20}`
	var q CatalogQuery
	if e := protocol.Decode([]byte(raw), &q); e != nil {
		t.Fatal(e)
	}
	bpm, year := 130.0, 2015
	item := CatalogItem{Item: Item{Metadata: metadata.Document{Title: "音/楽"}}, Attributes: CatalogAttributes{BPM: &bpm, Year: &year, Format: "flac", Labels: []string{"label"}, Credits: []CatalogCredit{{Name: "singer", Role: "performer"}}}}
	if !Matches(q, item) {
		t.Fatal("conjunctive match failed")
	}
	item.Attributes.BPM = nil
	if Matches(q, item) {
		t.Fatal("missing BPM matched")
	}
	item.Attributes.BPM = &bpm
	item.Attributes.Credits = []CatalogCredit{{Name: "Singer", Role: "composer"}, {Name: "Other", Role: "performer"}}
	if Matches(q, item) {
		t.Fatal("person and role matched different credits")
	}
	for _, bad := range []string{
		`{"instance_id":"home","query":"","kind":"track","match":"glob","filters":{"bpm_min":"120"},"offset":0,"limit":20}`,
		`{"instance_id":"home","query":"","kind":"track","match":"glob","filters":{"typo":1},"offset":0,"limit":20}`,
		`{"instance_id":"home","query":"","kind":"track","match":"glob","filters":{"bpm_min":140,"bpm_max":120},"offset":0,"limit":20}`,
		`{"instance_id":"home","query":"","kind":"track","match":"glob","filters":{},"offset":20,"limit":20}`,
		`{"instance_id":"home","query":"","kind":"track","match":"glob","filters":{"year_min":0},"offset":0,"limit":20}`,
		`{"instance_id":"home","query":"","kind":"invalid","match":"glob","filters":{},"offset":0,"limit":20}`,
	} {
		if e := protocol.Decode([]byte(bad), &q); e == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
func TestCatalogPageAndRegistration(t *testing.T) {
	ref := media.Reference{InstanceID: "home", Kind: "album", ID: "a"}
	page := CatalogPage{Items: []CatalogItem{{Item: Item{Reference: ref, Metadata: metadata.Document{Subject: ref, Title: "Album"}}}}, Total: 1, IndexID: "snapshot", IndexedAt: "2026-12-31T00:00:00Z"}
	raw, _ := json.Marshal(page)
	var decoded CatalogPage
	if e := protocol.Decode(raw, &decoded); e != nil {
		t.Fatal(e)
	}
	bad := 2
	page.NextOffset = &bad
	raw, _ = json.Marshal(page)
	if protocol.Decode(raw, &decoded) == nil {
		t.Fatal("bad pagination accepted")
	}
}

type catalogFixture struct{ wrongKind bool }

func (c catalogFixture) Search(context.Context, Query) (Page, error) {
	return Page{Items: []Item{}}, nil
}
func (c catalogFixture) Resolve(context.Context, media.Reference) (Descriptor, error) {
	return Descriptor{}, nil
}
func (c catalogFixture) CatalogCapabilities() CatalogCapabilities {
	return CatalogCapabilities{Kinds: []string{"album"}, Filters: map[string][]string{"album": {}}, Match: []string{"contains"}}
}
func (c catalogFixture) SearchCatalog(_ context.Context, q CatalogQuery) (CatalogPage, error) {
	kind := q.Kind
	if c.wrongKind {
		kind = "track"
	}
	r := media.Reference{InstanceID: q.InstanceID, Kind: kind, ID: "a"}
	return CatalogPage{Items: []CatalogItem{{Item: Item{Reference: r, Metadata: metadata.Document{Subject: r, Title: "Album"}}}}, Total: 1, IndexID: "index", IndexedAt: "2026-12-31T00:00:00Z"}, nil
}
func TestCatalogOptionalRegistration(t *testing.T) {
	for _, bad := range []bool{false, true} {
		b := &protocol.Backend{}
		Register(b, catalogFixture{bad})
		if !slices.Contains(b.Categories["source"].Operations, "search_catalog") {
			t.Fatal("capability missing")
		}
		q := CatalogQuery{InstanceID: "home", Kind: "album", Match: "contains", Limit: 20}
		raw, _ := json.Marshal(q)
		v, e := b.Handlers["source.search_catalog"](t.Context(), raw)
		if bad && e == nil || !bad && e != nil {
			t.Fatal(v, e)
		}
	}
}
