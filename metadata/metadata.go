// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package metadata defines direct information lookup. Candidate matching and
// adoption policy are deliberately not part of this first contract.
package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"math"
)

const Version = 1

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

// A Document is a provider observation, not an instruction to overwrite adopted
// metadata. The host records provider/session provenance separately.
type Document struct {
	Evaluated       []string           `json:"evaluated,omitempty"`
	Chapters        []Chapter          `json:"chapters,omitempty"`
	Credits         []Credit           `json:"credits,omitempty"`
	Subject         media.Reference    `json:"subject"`
	Title           string             `json:"title,omitempty"`
	Artists         []string           `json:"artists,omitempty"`
	Album           string             `json:"album,omitempty"`
	DurationSeconds *float64           `json:"duration_seconds,omitempty"`
	ExternalIDs     []media.ExternalID `json:"external_ids,omitempty"`
}

func (d *Document) UnmarshalJSON(b []byte) error {
	type plain Document
	var v plain
	if e := protocol.Decode(b, &v, "subject"); e != nil {
		return e
	}
	if v.DurationSeconds != nil && (*v.DurationSeconds < 0 || math.IsNaN(*v.DurationSeconds) || math.IsInf(*v.DurationSeconds, 0)) {
		return errors.New("invalid duration")
	}
	if e := validateDetails(Document(v)); e != nil {
		return e
	}
	*d = Document(v)
	return nil
}

type Provider interface {
	Get(context.Context, media.Reference) (Document, error)
}

func Register(b *protocol.Backend, p Provider) {
	if b.Categories == nil {
		b.Categories = map[string]protocol.Capability{}
	}
	if b.Handlers == nil {
		b.Handlers = map[string]protocol.Handler{}
	}
	b.Categories["metadata"] = protocol.Capability{Version: Version, Operations: []string{"get"}}
	b.Handlers["metadata.get"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Query
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid metadata query"}
		}
		d, e := p.Get(ctx, q.Subject)
		if e != nil {
			return nil, e
		}
		if d.Subject != q.Subject {
			return nil, errors.New("metadata subject mismatch")
		}
		wire, e := json.Marshal(d)
		var checked Document
		if e != nil || protocol.Decode(wire, &checked) != nil {
			return nil, errors.New("invalid metadata result")
		}
		return checked, nil
	}
}
