// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package media contains transport-neutral information references. These are
// not queue identities, delivery descriptors, or authentication-bearing URLs.
package media

import (
	"errors"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"strings"
)

type Reference struct {
	InstanceID string `json:"instance_id"`
	Kind       string `json:"kind"`
	ID         string `json:"id"`
}

func (r Reference) Validate() error {
	if r.InstanceID == "" || strings.ContainsAny(r.InstanceID, "/\\\x00") || r.InstanceID == "." || r.InstanceID == ".." || r.ID == "" {
		return errors.New("invalid reference")
	}
	switch r.Kind {
	case "track", "album", "artist", "recording", "release", "playlist":
		return nil
	}
	return errors.New("unsupported reference kind")
}
func (r *Reference) UnmarshalJSON(b []byte) error {
	type plain Reference
	var v plain
	if e := protocol.Decode(b, &v, "instance_id", "kind", "id"); e != nil {
		return e
	}
	*r = Reference(v)
	return r.Validate()
}

type ExternalID struct {
	Namespace string `json:"namespace"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
}

func (r *ExternalID) UnmarshalJSON(b []byte) error {
	type plain ExternalID
	var v plain
	if e := protocol.Decode(b, &v, "namespace", "kind", "id"); e != nil {
		return e
	}
	if v.Namespace == "" || v.Kind == "" || v.ID == "" {
		return errors.New("invalid external ID")
	}
	*r = ExternalID(v)
	return nil
}
