// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package artwork separates image enumeration from bounded byte delivery.
package artwork

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

const (
	Version  = 1
	MaxItems = 32
	MaxChunk = 32 * 1024
	MaxImage = 16 * 1024 * 1024
)

type Query struct {
	Subject media.Reference `json:"subject"`
}

func (q *Query) UnmarshalJSON(b []byte) error {
	type plain Query
	var v plain
	if e := protocol.Decode(b, &v, "subject"); e != nil {
		return e
	}
	*q = Query(v)
	return nil
}

type Item struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

func (i *Item) UnmarshalJSON(b []byte) error {
	type plain Item
	var v plain
	if e := protocol.Decode(b, &v, "id", "role"); e != nil {
		return e
	}
	if v.ID == "" {
		return errors.New("empty asset ID")
	}
	switch v.Role {
	case "front", "back", "artist", "other":
	default:
		return errors.New("invalid image role")
	}
	*i = Item(v)
	return nil
}

type Listing struct {
	Subject media.Reference `json:"subject"`
	Items   []Item          `json:"items"`
}

func (l *Listing) UnmarshalJSON(b []byte) error {
	type plain Listing
	var v plain
	if e := protocol.Decode(b, &v, "subject", "items"); e != nil {
		return e
	}
	if len(v.Items) > MaxItems {
		return errors.New("too many images")
	}
	seen := map[string]bool{}
	for _, i := range v.Items {
		if seen[i.ID] {
			return errors.New("duplicate image ID")
		}
		seen[i.ID] = true
	}
	*l = Listing(v)
	return nil
}

// ID binds an immutable image representation to the current session. Providers
// return NotFound if it expires; they must never mix versions across chunks.
type Read struct {
	ID     string `json:"id"`
	Offset int64  `json:"offset"`
	Limit  int    `json:"limit"`
}

func (r *Read) UnmarshalJSON(b []byte) error {
	type plain Read
	var v plain
	if e := protocol.Decode(b, &v, "id", "offset", "limit"); e != nil {
		return e
	}
	if v.ID == "" || v.Offset < 0 || v.Offset > MaxImage || v.Limit < 1 || v.Limit > MaxChunk {
		return errors.New("invalid image read")
	}
	*r = Read(v)
	return nil
}

type Chunk struct {
	ID     string `json:"id"`
	Offset int64  `json:"offset"`
	Total  int64  `json:"total"`
	MIME   string `json:"mime"`
	Data   []byte `json:"data"`
}

func (c *Chunk) UnmarshalJSON(b []byte) error {
	type plain Chunk
	var v plain
	if e := protocol.Decode(b, &v, "id", "offset", "total", "mime", "data"); e != nil {
		return e
	}
	if v.ID == "" || v.Offset < 0 || v.Total < 1 || v.Total > MaxImage || v.Offset > v.Total || len(v.Data) > MaxChunk || int64(len(v.Data)) > v.Total-v.Offset || len(v.Data) == 0 && v.Offset != v.Total {
		return errors.New("invalid image chunk")
	}
	if v.MIME != "image/jpeg" && v.MIME != "image/png" {
		return errors.New("unsupported image format")
	}
	*c = Chunk(v)
	return nil
}

type Provider interface {
	List(context.Context, media.Reference) (Listing, error)
	Read(context.Context, Read) (Chunk, error)
}

func Register(b *protocol.Backend, p Provider) {
	if b.Categories == nil {
		b.Categories = map[string]protocol.Capability{}
	}
	if b.Handlers == nil {
		b.Handlers = map[string]protocol.Handler{}
	}
	b.Categories["artwork"] = protocol.Capability{Version: Version, Operations: []string{"list", "read"}}
	b.Handlers["artwork.list"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Query
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid artwork query"}
		}
		v, e := p.List(ctx, q.Subject)
		if e != nil {
			return nil, e
		}
		if v.Subject != q.Subject {
			return nil, errors.New("artwork subject mismatch")
		}
		return checked(v, new(Listing))
	}
	b.Handlers["artwork.read"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Read
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid artwork read"}
		}
		v, e := p.Read(ctx, q)
		if e != nil {
			return nil, e
		}
		if v.ID != q.ID || v.Offset != q.Offset || len(v.Data) > q.Limit {
			return nil, errors.New("artwork read mismatch")
		}
		return checked(v, new(Chunk))
	}
}
func checked(value, target any) (any, error) {
	b, e := json.Marshal(value)
	if e != nil || protocol.Decode(b, target) != nil {
		return nil, errors.New("invalid artwork result")
	}
	return target, nil
}
