// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package source defines discovery and private late-resolution contracts.
package source

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/metadata"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

const Version = 1
const MaxLimit = 50

type Query struct {
	InstanceID string `json:"instance_id"`
	Query      string `json:"query"`
	Offset     int    `json:"offset"`
	Limit      int    `json:"limit"`
}

func (q *Query) UnmarshalJSON(b []byte) error {
	type plain Query
	var v plain
	if e := protocol.Decode(b, &v, "instance_id", "query", "offset", "limit"); e != nil {
		return e
	}
	if (media.Reference{InstanceID: v.InstanceID, Kind: "track", ID: "validation"}).Validate() != nil || v.Offset < 0 || v.Offset > 1000000 || v.Limit < 1 || v.Limit > MaxLimit || len(v.Query) > 4096 {
		return errors.New("invalid source query")
	}
	*q = Query(v)
	return nil
}

type Item struct {
	Reference media.Reference   `json:"reference"`
	Metadata  metadata.Document `json:"metadata"`
}
type Page struct {
	Items      []Item `json:"items"`
	Offset     int    `json:"offset"`
	NextOffset *int   `json:"next_offset,omitempty"`
}

func (p *Page) UnmarshalJSON(b []byte) error {
	type plain Page
	var v plain
	if e := protocol.Decode(b, &v, "items", "offset"); e != nil {
		return e
	}
	if v.Offset < 0 || len(v.Items) > MaxLimit || v.NextOffset != nil && *v.NextOffset <= v.Offset {
		return errors.New("invalid source page")
	}
	for _, i := range v.Items {
		if i.Reference.Validate() != nil || i.Reference != i.Metadata.Subject {
			return errors.New("invalid source item")
		}
	}
	*p = Page(v)
	return nil
}

type Resolve struct {
	Subject media.Reference `json:"subject"`
}

func (q *Resolve) UnmarshalJSON(b []byte) error {
	type plain Resolve
	var v plain
	if e := protocol.Decode(b, &v, "subject"); e != nil {
		return e
	}
	*q = Resolve(v)
	return nil
}

// Descriptor is private to the Source -> host -> Playback path, never public
// queue/status data. Headers and Location may contain authentication material.
type Descriptor struct {
	Subject  media.Reference   `json:"subject"`
	Kind     string            `json:"kind"`
	Location string            `json:"location"`
	Headers  map[string]string `json:"headers,omitempty"`
	Metadata metadata.Document `json:"metadata"`
}

func (d *Descriptor) UnmarshalJSON(b []byte) error {
	type plain Descriptor
	var v plain
	if e := protocol.Decode(b, &v, "subject", "kind", "location", "metadata"); e != nil {
		return e
	}
	if v.Subject != v.Metadata.Subject || v.Location == "" {
		return errors.New("invalid descriptor")
	}
	switch v.Kind {
	case "http":
		u, e := url.Parse(v.Location)
		if e != nil || u.Host == "" || u.User != nil || u.Scheme != "http" && u.Scheme != "https" {
			return errors.New("invalid delivery URL")
		}
	case "local-file":
		if len(v.Headers) > 0 {
			return errors.New("local delivery cannot have headers")
		}
	default:
		return errors.New("unsupported delivery kind")
	}
	*d = Descriptor(v)
	return nil
}

type Provider interface {
	Search(context.Context, Query) (Page, error)
	Resolve(context.Context, media.Reference) (Descriptor, error)
}

func Register(b *protocol.Backend, p Provider) {
	if b.Categories == nil {
		b.Categories = map[string]protocol.Capability{}
	}
	if b.Handlers == nil {
		b.Handlers = map[string]protocol.Handler{}
	}
	b.Categories["source"] = protocol.Capability{Version: Version, Operations: []string{"search", "browse", "resolve"}}
	if inspector, ok := p.(Inspector); ok {
		cap := b.Categories["source"]
		cap.Operations = append(cap.Operations, "inspect")
		b.Categories["source"] = cap
		b.Handlers["source.inspect"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
			var q Resolve
			if protocol.Decode(raw, &q) != nil || q.Subject.Kind != "track" {
				return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid inspection subject"}
			}
			d, e := inspector.Inspect(ctx, q.Subject)
			if e != nil {
				return nil, e
			}
			if d.Subject != q.Subject || d.Kind != "http" {
				return nil, errors.New("invalid inspection descriptor")
			}
			return checked(d, new(Descriptor))
		}
	}

	if importer, ok := p.(Importer); ok {
		cap := b.Categories["source"]
		cap.Operations = append(cap.Operations, "import")
		b.Categories["source"] = cap
		b.Handlers["source.import"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
			var q ImportQuery
			if protocol.Decode(raw, &q) != nil {
				return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid import query"}
			}
			item, e := importer.Import(ctx, q)
			if e != nil {
				return nil, e
			}
			if item.Reference.InstanceID != q.InstanceID || item.Reference.Kind != "track" || item.Metadata.Subject != item.Reference {
				return nil, errors.New("invalid imported reference")
			}
			return checked(item, new(Item))
		}
	}
	if browser, ok := p.(Browser); ok {
		cap := b.Categories["source"]
		cap.Operations = append(cap.Operations, "children")
		b.Categories["source"] = cap
		b.Handlers["source.children"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
			var q BrowseQuery
			if protocol.Decode(raw, &q) != nil {
				return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid browse query"}
			}
			v, e := browser.Browse(ctx, q)
			if e != nil {
				return nil, e
			}
			return checked(v, new(Page))
		}
	}
	registerCatalog(b, p)
	for _, method := range []string{"source.search", "source.browse"} {
		b.Handlers[method] = func(ctx context.Context, raw json.RawMessage) (any, error) {
			var q Query
			if protocol.Decode(raw, &q) != nil {
				return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid source query"}
			}
			v, e := p.Search(ctx, q)
			if e != nil {
				return nil, e
			}
			return checked(v, new(Page))
		}
	}
	b.Handlers["source.resolve"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Resolve
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid resolve query"}
		}
		v, e := p.Resolve(ctx, q.Subject)
		if e != nil {
			return nil, e
		}
		if v.Subject != q.Subject {
			return nil, errors.New("resolve subject mismatch")
		}
		return checked(v, new(Descriptor))
	}
}
func checked(value, target any) (any, error) {
	b, e := json.Marshal(value)
	if e != nil || protocol.Decode(b, target) != nil {
		return nil, errors.New("invalid source result")
	}
	return target, nil
}

// Inspector exposes original bytes for bounded host-mediated information lookup,
// separately from playback Resolve. The private DTO is reused, not the operation.
type Inspector interface {
	Inspect(context.Context, media.Reference) (Descriptor, error)
}
