// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dfmpd/dfmpd-sdk/protocol"
)

// Catalog is an optional capability; legacy search remains track-only. Each
// kind has independent pagination. Filters are conjunctive and serializable for
// future saved searches; no natural-language interpretation is performed.
type CatalogFilters struct {
	BPMMin          *float64 `json:"bpm_min,omitempty"`
	BPMMax          *float64 `json:"bpm_max,omitempty"`
	YearMin         *int     `json:"year_min,omitempty"`
	YearMax         *int     `json:"year_max,omitempty"`
	OriginalYearMin *int     `json:"original_year_min,omitempty"`
	OriginalYearMax *int     `json:"original_year_max,omitempty"`
	Label           string   `json:"label,omitempty"`
	Format          string   `json:"format,omitempty"`
	Medium          string   `json:"medium,omitempty"`
	Genre           string   `json:"genre,omitempty"`
	Contributor     string   `json:"contributor,omitempty"`
	Role            string   `json:"role,omitempty"`
}

func (f *CatalogFilters) UnmarshalJSON(b []byte) error {
	type plain CatalogFilters
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil {
		return errors.New("filters must be an object")
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("filter values must not be null")
		}
	}
	var v plain
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("invalid filters")
	}
	*f = CatalogFilters(v)
	return nil
}

func (f CatalogFilters) Fields() []string {
	fields := []string{}
	if f.BPMMin != nil || f.BPMMax != nil {
		fields = append(fields, "bpm")
	}
	if f.YearMin != nil || f.YearMax != nil {
		fields = append(fields, "year")
	}
	if f.OriginalYearMin != nil || f.OriginalYearMax != nil {
		fields = append(fields, "original_year")
	}
	for _, v := range []struct{ name, value string }{{"label", f.Label}, {"format", f.Format}, {"medium", f.Medium}, {"genre", f.Genre}, {"contributor", f.Contributor}, {"role", f.Role}} {
		if v.value != "" {
			fields = append(fields, v.name)
		}
	}
	return fields
}

type CatalogQuery struct {
	InstanceID string         `json:"instance_id"`
	Query      string         `json:"query"`
	Kind       string         `json:"kind"`
	Match      string         `json:"match"`
	Filters    CatalogFilters `json:"filters"`
	Offset     int            `json:"offset"`
	Limit      int            `json:"limit"`
	IndexID    string         `json:"index_id,omitempty"`
	Refresh    bool           `json:"refresh,omitempty"`
}

func (q CatalogQuery) Validate() error {
	raw, _ := json.Marshal(Query{InstanceID: q.InstanceID, Query: q.Query, Offset: q.Offset, Limit: q.Limit})
	var basic Query
	if protocol.Decode(raw, &basic) != nil || !slices.Contains([]string{"album", "artist", "track", "playlist"}, q.Kind) || !slices.Contains([]string{"contains", "glob"}, q.Match) || len(q.IndexID) > 128 || q.Refresh && (q.Offset != 0 || q.IndexID != "") || q.Offset > 0 && q.IndexID == "" {
		return errors.New("invalid catalog query")
	}
	f := q.Filters
	for _, n := range []*float64{f.BPMMin, f.BPMMax} {
		if n != nil && (*n < 0 || math.IsNaN(*n) || math.IsInf(*n, 0)) {
			return errors.New("invalid BPM")
		}
	}
	if f.BPMMin != nil && f.BPMMax != nil && *f.BPMMin > *f.BPMMax {
		return errors.New("invalid BPM range")
	}
	for _, r := range [][2]*int{{f.YearMin, f.YearMax}, {f.OriginalYearMin, f.OriginalYearMax}} {
		for _, n := range r {
			if n != nil && (*n < 1 || *n > 9999) {
				return errors.New("invalid year")
			}
		}
		if r[0] != nil && r[1] != nil && *r[0] > *r[1] {
			return errors.New("invalid year range")
		}
	}
	for _, s := range []string{f.Label, f.Format, f.Medium, f.Genre, f.Contributor, f.Role} {
		if len(s) > 512 {
			return errors.New("oversized filter")
		}
	}
	return nil
}
func (q *CatalogQuery) UnmarshalJSON(b []byte) error {
	type plain CatalogQuery
	var v plain
	if e := protocol.Decode(b, &v, "instance_id", "query", "kind", "match", "filters", "offset", "limit"); e != nil {
		return e
	}
	*q = CatalogQuery(v)
	return q.Validate()
}

type CatalogCredit struct {
	Name    string `json:"name"`
	Role    string `json:"role"`
	SubRole string `json:"sub_role,omitempty"`
	ID      string `json:"id,omitempty"`
}
type CatalogAttributes struct {
	BPM          *float64        `json:"bpm,omitempty"`
	Year         *int            `json:"year,omitempty"`
	OriginalYear *int            `json:"original_year,omitempty"`
	Labels       []string        `json:"labels,omitempty"`
	Format       string          `json:"format,omitempty"`
	Medium       string          `json:"medium,omitempty"`
	Genres       []string        `json:"genres,omitempty"`
	Credits      []CatalogCredit `json:"credits,omitempty"`
}
type CatalogItem struct {
	Item
	Attributes CatalogAttributes `json:"attributes"`
}
type CatalogPage struct {
	Items      []CatalogItem `json:"items"`
	Offset     int           `json:"offset"`
	NextOffset *int          `json:"next_offset"`
	Total      int           `json:"total"`
	IndexID    string        `json:"index_id"`
	IndexedAt  string        `json:"indexed_at"`
}

func (p *CatalogPage) UnmarshalJSON(b []byte) error {
	type plain CatalogPage
	var v plain
	if e := protocol.Decode(b, &v, "items", "offset", "total", "index_id", "indexed_at"); e != nil {
		return e
	}
	if v.Items == nil || len(v.Items) > MaxLimit || v.Offset < 0 || v.Total < 0 || v.IndexID == "" || len(v.IndexID) > 128 || v.IndexedAt == "" || len(v.Items) > max(0, v.Total-v.Offset) || (v.Offset+len(v.Items) < v.Total && v.NextOffset == nil) || v.NextOffset != nil && (*v.NextOffset != v.Offset+len(v.Items) || *v.NextOffset >= v.Total || len(v.Items) == 0) {
		return errors.New("invalid catalog page")
	}
	if _, e := time.Parse(time.RFC3339Nano, v.IndexedAt); e != nil {
		return e
	}
	for _, item := range v.Items {
		a := item.Attributes
		if a.BPM != nil && (*a.BPM <= 0 || math.IsNaN(*a.BPM) || math.IsInf(*a.BPM, 0)) {
			return errors.New("invalid catalog BPM")
		}
		for _, year := range []*int{a.Year, a.OriginalYear} {
			if year != nil && (*year < 1 || *year > 9999) {
				return errors.New("invalid catalog year")
			}
		}
		if len(a.Credits) > 256 || len(a.Labels) > 128 || len(a.Genres) > 128 {
			return errors.New("catalog attributes exceed limits")
		}
		if item.Reference.Validate() != nil || item.Reference != item.Metadata.Subject {
			return errors.New("invalid catalog item")
		}
	}
	*p = CatalogPage(v)
	return nil
}

type CatalogCapabilities struct {
	Kinds   []string            `json:"kinds"`
	Filters map[string][]string `json:"filters"`
	Match   []string            `json:"match"`
}
type CatalogSearcher interface {
	SearchCatalog(context.Context, CatalogQuery) (CatalogPage, error)
	CatalogCapabilities() CatalogCapabilities
}

func registerCatalog(b *protocol.Backend, p Provider) {
	c, ok := p.(CatalogSearcher)
	if !ok {
		return
	}
	cap := b.Categories["source"]
	cap.Operations = append(cap.Operations, "search_catalog", "search_capabilities")
	b.Categories["source"] = cap
	b.Handlers["source.search_capabilities"] = func(_ context.Context, raw json.RawMessage) (any, error) {
		if protocol.Decode(raw, &struct{}{}) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid capability query"}
		}
		return c.CatalogCapabilities(), nil
	}
	b.Handlers["source.search_catalog"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q CatalogQuery
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid catalog query"}
		}
		v, e := c.SearchCatalog(ctx, q)
		if e != nil {
			return nil, e
		}
		if v.Offset != q.Offset || len(v.Items) > q.Limit {
			return nil, errors.New("catalog pagination mismatch")
		}
		for _, item := range v.Items {
			if item.Reference.InstanceID != q.InstanceID || item.Reference.Kind != q.Kind {
				return nil, errors.New("catalog reference mismatch")
			}
		}
		return checked(v, new(CatalogPage))
	}
}

// Matches performs Unicode case-insensitive text matching. Glob supports only
// * and ? (including slash); other characters are literal. Filter text is exact.
func Matches(q CatalogQuery, item CatalogItem) bool { return CatalogMatcher(q)(item) }
func CatalogMatcher(q CatalogQuery) func(CatalogItem) bool {
	var re *regexp.Regexp
	if q.Match == "glob" && q.Query != "" {
		pattern := regexp.QuoteMeta(strings.ToLower(q.Query))
		pattern = strings.ReplaceAll(strings.ReplaceAll(pattern, `\*`, ".*"), `\?`, ".")
		re = regexp.MustCompile("(?s)^(?:" + pattern + ")$")
	}
	return func(item CatalogItem) bool {
		text := item.Metadata.Title + "\n" + strings.Join(item.Metadata.Artists, "\n") + "\n" + item.Metadata.Album
		if q.Query != "" {
			if q.Match == "glob" {
				found := false
				for _, s := range strings.Split(text, "\n") {
					if re.MatchString(strings.ToLower(s)) {
						found = true
						break
					}
				}
				if !found {
					return false
				}
			} else if !strings.Contains(strings.ToLower(text), strings.ToLower(q.Query)) {
				return false
			}
		}
		a, f := item.Attributes, q.Filters
		number := func(n, min, max *float64) bool {
			return min == nil && max == nil || n != nil && (min == nil || *n >= *min) && (max == nil || *n <= *max)
		}
		year := func(n, min, max *int) bool {
			return min == nil && max == nil || n != nil && (min == nil || *n >= *min) && (max == nil || *n <= *max)
		}
		has := func(values []string, want string) bool {
			if want == "" {
				return true
			}
			for _, v := range values {
				if strings.EqualFold(v, want) {
					return true
				}
			}
			return false
		}
		if !number(a.BPM, f.BPMMin, f.BPMMax) || !year(a.Year, f.YearMin, f.YearMax) || !year(a.OriginalYear, f.OriginalYearMin, f.OriginalYearMax) || !has(a.Labels, f.Label) || !has(a.Genres, f.Genre) || !has([]string{a.Format}, f.Format) || !has([]string{a.Medium}, f.Medium) {
			return false
		}
		if f.Contributor != "" || f.Role != "" {
			for _, c := range a.Credits {
				if (f.Contributor == "" || strings.EqualFold(c.Name, f.Contributor)) && (f.Role == "" || strings.EqualFold(c.Role, f.Role)) {
					return true
				}
			}
			return false
		}
		return true
	}
}
