// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lyrics preserves independent main, pronunciation and translation
// layers. Timings are milliseconds; cue offsets are inclusive UTF-8 byte offsets
// into their CueLine.Value. Text must not be normalized before applying offsets.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

const Version = 1
const MaxChunk = 32768
const MaxDocument = 2 * 1024 * 1024

type Line struct {
	Value string `json:"value"`
	Start *int64 `json:"start,omitempty"`
	End   *int64 `json:"end,omitempty"`
}
type Cue struct {
	Start     int64 `json:"start"`
	End       int64 `json:"end"`
	ByteStart int   `json:"byte_start"`
	ByteEnd   int   `json:"byte_end"`
}
type CueLine struct {
	Start *int64 `json:"start,omitempty"`
	End   *int64 `json:"end,omitempty"`
	Index int    `json:"index"`
	Value string `json:"value"`
	Agent string `json:"agent,omitempty"`
	Role  string `json:"role,omitempty"`
	Cues  []Cue  `json:"cues,omitempty"`
}
type Agent struct {
	Role string `json:"role,omitempty"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Type string `json:"type,omitempty"`
	Main bool   `json:"main,omitempty"`
}
type Layer struct {
	Kind     string    `json:"kind"`
	Language string    `json:"language"`
	Synced   bool      `json:"synced"`
	Offset   int64     `json:"offset_ms"`
	Lines    []Line    `json:"lines"`
	CueLines []CueLine `json:"cue_lines,omitempty"`
	Agents   []Agent   `json:"agents,omitempty"`
}
type Document struct {
	Subject  media.Reference `json:"subject"`
	Enhanced bool            `json:"enhanced"`
	Layers   []Layer         `json:"layers"`
}
type Query struct {
	Subject    media.Reference `json:"subject"`
	DocumentID string          `json:"document_id,omitempty"`
	Offset     int             `json:"offset"`
	Limit      int             `json:"limit"`
}

func (q *Query) UnmarshalJSON(b []byte) error {
	type plain Query
	var v plain
	if e := protocol.Decode(b, &v, "subject", "offset", "limit"); e != nil {
		return e
	}
	if v.Offset < 0 || v.Offset > MaxDocument || v.Limit < 1 || v.Limit > MaxChunk || v.Offset > 0 && v.DocumentID == "" {
		return errors.New("invalid lyrics range")
	}
	*q = Query(v)
	return nil
}

type Chunk struct {
	Subject    media.Reference `json:"subject"`
	DocumentID string          `json:"document_id"`
	Offset     int             `json:"offset"`
	Total      int             `json:"total"`
	Data       []byte          `json:"data"`
}

func (c *Chunk) UnmarshalJSON(b []byte) error {
	type plain Chunk
	var v plain
	if e := protocol.Decode(b, &v, "subject", "document_id", "offset", "total", "data"); e != nil {
		return e
	}
	if v.DocumentID == "" || v.Offset < 0 || v.Total < 1 || v.Total > MaxDocument || v.Offset > v.Total || len(v.Data) > MaxChunk || len(v.Data) > v.Total-v.Offset || len(v.Data) == 0 && v.Offset != v.Total {
		return errors.New("invalid lyrics chunk")
	}
	*c = Chunk(v)
	return nil
}

type Provider interface {
	Lyrics(context.Context, Query) (Chunk, error)
}

func Register(b *protocol.Backend, p Provider) {
	if b.Categories == nil {
		b.Categories = map[string]protocol.Capability{}
	}
	if b.Handlers == nil {
		b.Handlers = map[string]protocol.Handler{}
	}
	b.Categories["lyrics"] = protocol.Capability{Version: Version, Operations: []string{"get"}}
	b.Handlers["lyrics.get"] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var q Query
		if protocol.Decode(raw, &q) != nil {
			return nil, &protocol.Error{Code: protocol.InvalidInput, Message: "invalid lyrics query"}
		}
		v, e := p.Lyrics(ctx, q)
		if e != nil {
			return nil, e
		}
		if v.Subject != q.Subject || v.Offset != q.Offset || len(v.Data) > q.Limit || q.DocumentID != "" && q.DocumentID != v.DocumentID {
			return nil, errors.New("lyrics result mismatch")
		}
		data, e := json.Marshal(v)
		var checked Chunk
		if e != nil || protocol.Decode(data, &checked) != nil {
			return nil, errors.New("invalid lyrics result")
		}
		return checked, nil
	}
}
