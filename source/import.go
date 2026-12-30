// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

// ImportQuery resolves a public/user-supplied URI to a Source-owned identity.
// Playback delivery remains private and is resolved again immediately before use.
type ImportQuery struct {
	InstanceID string `json:"instance_id"`
	URI        string `json:"uri"`
}

func (q *ImportQuery) UnmarshalJSON(b []byte) error {
	type plain ImportQuery
	var v plain
	if e := protocol.Decode(b, &v, "instance_id", "uri"); e != nil {
		return e
	}
	if (media.Reference{InstanceID: v.InstanceID, Kind: "track", ID: "validation"}).Validate() != nil || v.URI == "" || len(v.URI) > 4096 || !utf8.ValidString(v.URI) {
		return errors.New("invalid import query")
	}
	*q = ImportQuery(v)
	return nil
}

type Importer interface {
	Import(context.Context, ImportQuery) (Item, error)
}
