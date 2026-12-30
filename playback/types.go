// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package playback provides the experimental Playback stdio protocol and backend contract.
// It does not manage plugin processes or depend on the DFMPD daemon.
package playback

import "context"

// Input is a provisional playback location, not a media identity or Source
// descriptor. Local-file remains the default; typed HTTP is an optional negotiated extension.
type Input struct {
	Location string `json:"location"`
	Kind     string `json:"kind,omitempty"`
}

type State string

const (
	Idle    State = "idle"
	Loading State = "loading"
	Playing State = "playing"
	Paused  State = "paused"
	Failed  State = "failed"
)

// Status describes observed backend state, not authoritative Core state.
// A nil position means it is not currently available; values are in seconds.
type Status struct {
	Duration  *float64 `json:"duration_seconds,omitempty"`
	Volume    *float64 `json:"volume_percent,omitempty"`
	EndReason string   `json:"end_reason,omitempty"`
	// Idle reports no active input; Paused records pause intent, even while idle.
	Idle     bool     `json:"idle"`
	Paused   bool     `json:"paused"`
	State    State    `json:"state"`
	Position *float64 `json:"position_seconds,omitempty"`
	Failure  *Error   `json:"failure,omitempty"`
}

type Code string

const (
	InvalidInput Code = "invalid_input"
	Unavailable  Code = "unavailable"
	Rejected     Code = "rejected"
	TimedOut     Code = "timed_out"
	Canceled     Code = "canceled"
	Closed       Code = "closed"
	MediaFailed  Code = "media_failed"
)

// Error contains portable diagnostics. No backend response or process handle
// crosses this boundary. Code, rather than Message, is for programmatic use.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }
func (e *Error) Is(target error) bool {
	if target == context.Canceled {
		return e.Code == Canceled
	}
	if target == context.DeadlineExceeded {
		return e.Code == TimedOut
	}
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

// Backend serializes operations and supports cancellation while waiting.
// Play replaces the current input and resumes; success means acceptance, not
// audible playback. Pause/Resume set intent even while idle. Seek is absolute,
// finite, nonnegative seconds; completion is observed with Status.
// Context/error are local backend call semantics, never serialized as Go values.
// Close is idempotent and owns backend cleanup.
type Backend interface {
	Play(context.Context, Input) error
	Pause(context.Context) error
	Resume(context.Context) error
	Stop(context.Context) error
	Seek(context.Context, float64) error
	Status(context.Context) (Status, error)
	Close() error
}

// Optional additive v1 capabilities. Old backends need not implement these.
type VolumeBackend interface {
	SetVolume(context.Context, float64) error
}

// PausedBackend loads a new input without starting audible playback. Hosts must
// negotiate play_paused rather than assuming unknown fields change Play.
type PausedBackend interface {
	PlayPaused(context.Context, Input) error
}
type InputCapabilities interface{ SupportedInputs() []string }
type VolumeParams struct {
	Percent float64 `json:"percent"`
}

func (p *VolumeParams) UnmarshalJSON(b []byte) error {
	type plain VolumeParams
	var v plain
	if e := DecodeRequired(b, &v, "percent"); e != nil {
		return e
	}
	if !finiteSeconds(v.Percent) || v.Percent > 100 {
		return invalidParams()
	}
	*p = VolumeParams(v)
	return nil
}
