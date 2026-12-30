// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"math"
	"net"
	"net/url"
	"slices"
)

const MaxChapters = 128
const MaxInspectionBytes = 16 * 1024 * 1024

type Chapter struct {
	Title string   `json:"title,omitempty"`
	Start float64  `json:"start_seconds"`
	End   *float64 `json:"end_seconds,omitempty"`
}
type Credit struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func validateDetails(d Document) error {
	if len(d.Evaluated) > 6 {
		return errors.New("invalid evaluated facets")
	}
	for _, facet := range d.Evaluated {
		if !slices.Contains([]string{"basic", "credits", "chapters", "identification", "artwork", "lyrics"}, facet) {
			return errors.New("unknown evaluated facet")
		}
	}
	if len(d.Chapters) > MaxChapters || len(d.Credits) > 64 {
		return errors.New("metadata detail limit")
	}
	for i, c := range d.Chapters {
		if !finite(c.Start) || c.Start < 0 || len(c.Title) > 256 || i > 0 && c.Start <= d.Chapters[i-1].Start || c.End != nil && (!finite(*c.End) || *c.End <= c.Start || i+1 < len(d.Chapters) && *c.End > d.Chapters[i+1].Start) {
			return errors.New("invalid chapters")
		}
	}
	for _, c := range d.Credits {
		if c.Name == "" || c.Role == "" || len(c.Name) > 512 || len(c.Role) > 64 {
			return errors.New("invalid credit")
		}
	}
	return nil
}

// Inspection is a host-issued, ephemeral, one-use loopback resource. Original
// Source URLs, headers and credentials never cross this boundary. The resource
// identifies the exact Source subject; it is not candidate matching.
type Inspection struct {
	Subject     media.Reference `json:"subject"`
	ResourceURL string          `json:"resource_url"`
	MaxBytes    int64           `json:"max_bytes"`
}

func (q *Inspection) UnmarshalJSON(data []byte) error {
	type plain Inspection
	var v plain
	if e := protocol.Decode(data, &v, "subject", "resource_url", "max_bytes"); e != nil {
		return e
	}
	u, e := url.Parse(v.ResourceURL)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() || u.Port() == "" || len(u.Path) < 2 || v.MaxBytes < 4 || v.MaxBytes > MaxInspectionBytes || v.Subject.Kind != "track" {
		return errors.New("invalid inspection resource")
	}
	*q = Inspection(v)
	return nil
}

type Inspector interface {
	Inspect(context.Context, Inspection) (Document, error)
}

func RegisterInspector(b *protocol.Backend, p Inspector) {
	if b.Categories == nil {
		b.Categories = map[string]protocol.Capability{}
	}
	if b.Handlers == nil {
		b.Handlers = map[string]protocol.Handler{}
	}
	cap := b.Categories["metadata"]
	cap.Version = Version
	if !slices.Contains(cap.Operations, "inspect") {
		cap.Operations = append(cap.Operations, "inspect")
	}
	b.Categories["metadata"] = cap
	b.Handlers["metadata.inspect"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Inspection
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid inspection"}
		}
		d, e := p.Inspect(ctx, q)
		if e != nil {
			return nil, e
		}
		if d.Subject != q.Subject {
			return nil, errors.New("inspection subject mismatch")
		}
		data, e := json.Marshal(d)
		var checked Document
		if e != nil || protocol.Decode(data, &checked) != nil {
			return nil, errors.New("invalid inspection result")
		}
		return checked, nil
	}
}

// Unify migrates information capabilities while preserving their DTOs. Legacy
// host support is an explicit host bridge, not duplicate advertised categories.
func Unify(b *protocol.Backend) {
	if b.Categories == nil {
		return
	}
	cap := b.Categories["metadata"]
	cap.Version = Version
	for _, binding := range []struct{ category, operation, newOperation string }{{"artwork", "list", "artwork_list"}, {"artwork", "read", "artwork_read"}, {"lyrics", "get", "lyrics_get"}} {
		old := binding.category + "." + binding.operation
		if handler := b.Handlers[old]; handler != nil {
			b.Handlers["metadata."+binding.newOperation] = handler
			if !slices.Contains(cap.Operations, binding.newOperation) {
				cap.Operations = append(cap.Operations, binding.newOperation)
			}
			delete(b.Handlers, old)
		}
		delete(b.Categories, binding.category)
	}
	if len(cap.Operations) > 0 {
		b.Categories["metadata"] = cap
	}
}

func (c *Chapter) UnmarshalJSON(raw []byte) error {
	type plain Chapter
	var v plain
	if e := protocol.Decode(raw, &v, "start_seconds"); e != nil {
		return e
	}
	*c = Chapter(v)
	return nil
}
func (c *Credit) UnmarshalJSON(raw []byte) error {
	type plain Credit
	var v plain
	if e := protocol.Decode(raw, &v, "name", "role"); e != nil {
		return e
	}
	*c = Credit(v)
	return nil
}
