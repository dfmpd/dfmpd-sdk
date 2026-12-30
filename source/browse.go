// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"

	"github.com/dfmpd/dfmpd-sdk/media"
	"github.com/dfmpd/dfmpd-sdk/protocol"
)

// BrowseQuery belongs to the optional source.children operation. Legacy browse
// is unchanged; hosts must not silently send hierarchy queries to Search.
type BrowseQuery struct {
	InstanceID string           `json:"instance_id"`
	Collection string           `json:"collection,omitempty"`
	Parent     *media.Reference `json:"parent,omitempty"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
}

func (q BrowseQuery) Validate() error {
	if (media.Reference{InstanceID: q.InstanceID, Kind: "track", ID: "validation"}).Validate() != nil || q.Offset < 0 || q.Offset > 1000000 || q.Limit < 1 || q.Limit > MaxLimit {
		return errors.New("invalid browse query")
	}
	if q.Parent != nil {
		if q.Parent.Validate() != nil || q.Parent.InstanceID != q.InstanceID || q.Collection != "" {
			return errors.New("invalid browse parent")
		}
		switch q.Parent.Kind {
		case "artist", "album", "playlist":
		default:
			return errors.New("unsupported browse parent")
		}
	} else {
		switch q.Collection {
		case "artists", "albums", "playlists":
		default:
			return errors.New("invalid browse collection")
		}
	}
	return nil
}
func (q *BrowseQuery) UnmarshalJSON(b []byte) error {
	type plain BrowseQuery
	var v plain
	if e := protocol.Decode(b, &v, "instance_id", "offset", "limit"); e != nil {
		return e
	}
	*q = BrowseQuery(v)
	return q.Validate()
}

type Browser interface {
	Browse(context.Context, BrowseQuery) (Page, error)
}
