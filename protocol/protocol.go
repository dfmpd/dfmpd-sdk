// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package protocol defines the experimental multi-capability connector contract.
// It is independent of Playback v1, client IPC, and process supervision.
package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Version           = 2
	MaxFrame          = 64 * 1024
	MaxConcurrent     = 8
	StartupTimeout    = 5 * time.Second
	RequestTimeout    = 10 * time.Second
	ShutdownTimeout   = 3 * time.Second
	CancellationGrace = time.Second
)

type Code string

const (
	InvalidInput Code = "invalid_input"
	NotFound     Code = "not_found"
	Unsupported  Code = "unsupported"
	Unauthorized Code = "unauthorized"
	Unavailable  Code = "unavailable"
	Busy         Code = "busy"
	TimedOut     Code = "timed_out"
	Canceled     Code = "canceled"
)

type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }
func (e *Error) Is(target error) bool {
	return target == context.DeadlineExceeded && e.Code == TimedOut || target == context.Canceled && e.Code == Canceled
}
func (e Error) Validate() error {
	switch e.Code {
	case InvalidInput, NotFound, Unsupported, Unauthorized, Unavailable, Busy, TimedOut, Canceled:
	default:
		return errors.New("invalid error code")
	}
	if e.Message == "" {
		return errors.New("empty error message")
	}
	return nil
}
func (e *Error) UnmarshalJSON(b []byte) error {
	type plain Error
	var v plain
	if err := Decode(b, &v, "code", "message"); err != nil {
		return err
	}
	*e = Error(v)
	return e.Validate()
}

type Request struct {
	JSONRPC  string          `json:"jsonrpc"`
	ID       string          `json:"id"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
	Deadline int64           `json:"deadline_unix_ms"`
}
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    *Error `json:"data"`
}

func validID(id string) bool {
	n, e := strconv.ParseUint(id, 10, 64)
	return e == nil && n > 0 && strconv.FormatUint(n, 10) == id
}
func (r *Request) UnmarshalJSON(b []byte) error {
	type plain Request
	var v plain
	if e := Decode(b, &v, "jsonrpc", "id", "method", "params", "deadline_unix_ms"); e != nil {
		return e
	}
	if v.JSONRPC != "2.0" || !validID(v.ID) || v.Method == "" || v.Deadline <= 0 {
		return errors.New("invalid request")
	}
	if e := Decode(v.Params, &struct{}{}); e != nil {
		return e
	}
	*r = Request(v)
	return nil
}
func (r *Response) UnmarshalJSON(b []byte) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil {
		return errors.New("invalid response")
	}
	_, hasResult := fields["result"]
	_, hasError := fields["error"]
	if hasResult == hasError {
		return errors.New("expected one result or error")
	}
	type plain Response
	var v plain
	if e := Decode(b, &v, "jsonrpc", "id"); e != nil {
		return e
	}
	if v.JSONRPC != "2.0" || !validID(v.ID) || (v.Result != nil) == (v.Error != nil) || hasError && v.Error == nil {
		return errors.New("invalid response")
	}
	if v.Error != nil {
		if v.Error.Code == 0 || v.Error.Message == "" || v.Error.Data == nil {
			return errors.New("invalid RPC error")
		}
	} else if e := Decode(v.Result, &struct{}{}); e != nil {
		return e
	}
	*r = Response(v)
	return nil
}

type Initialization struct {
	Version  int             `json:"protocol_version"`
	Settings json.RawMessage `json:"settings"`
}

func (i *Initialization) UnmarshalJSON(b []byte) error {
	type plain Initialization
	var v plain
	if e := Decode(b, &v, "protocol_version", "settings"); e != nil {
		return e
	}
	if v.Version != Version {
		return errors.New("unsupported protocol version")
	}
	if e := Decode(v.Settings, &struct{}{}); e != nil {
		return e
	}
	*i = Initialization(v)
	return nil
}

type Capability struct {
	Version    int      `json:"version"`
	Operations []string `json:"operations"`
}

func (c *Capability) UnmarshalJSON(b []byte) error {
	type plain Capability
	var v plain
	if e := Decode(b, &v, "version", "operations"); e != nil {
		return e
	}
	if v.Version < 1 || len(v.Operations) == 0 {
		return errors.New("invalid capability")
	}
	seen := map[string]bool{}
	for _, op := range v.Operations {
		if !token(op) || seen[op] {
			return errors.New("invalid operation")
		}
		seen[op] = true
	}
	*c = Capability(v)
	return nil
}

type Capabilities struct {
	Version    int                   `json:"protocol_version"`
	Name       string                `json:"name"`
	Categories map[string]Capability `json:"categories"`
}

func token(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}
func (c *Capabilities) UnmarshalJSON(b []byte) error {
	type plain Capabilities
	var v plain
	if e := Decode(b, &v, "protocol_version", "name", "categories"); e != nil {
		return e
	}
	if v.Version != Version || strings.TrimSpace(v.Name) == "" || len(v.Categories) == 0 {
		return errors.New("invalid capabilities")
	}
	for name := range v.Categories {
		if !token(name) || name == "plugin" {
			return errors.New("invalid category")
		}
	}
	*c = Capabilities(v)
	return nil
}
func (c Capabilities) Supports(method string) bool {
	category, op, ok := strings.Cut(method, ".")
	if !ok {
		return false
	}
	for _, supported := range c.Categories[category].Operations {
		if supported == op {
			return true
		}
	}
	return false
}

type Accepted struct {
	Accepted bool `json:"accepted"`
}

func (a *Accepted) UnmarshalJSON(b []byte) error {
	type plain Accepted
	var v plain
	if e := Decode(b, &v, "accepted"); e != nil {
		return e
	}
	if !v.Accepted {
		return errors.New("not accepted")
	}
	*a = Accepted(v)
	return nil
}

// Decode rejects duplicate keys, nonobjects, null required fields and trailing
// values. Unknown additive fields are allowed. Errors never echo source values.
func Decode(b []byte, v any, required ...string) error {
	if !utf8.Valid(b) {
		return errors.New("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e := unique(d); e != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("invalid JSON")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || fields == nil {
		return errors.New("expected object")
	}
	for _, k := range required {
		if value, ok := fields[k]; !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("missing required field %s", k)
		}
	}
	if json.Unmarshal(b, v) != nil {
		return errors.New("invalid field type or value")
	}
	return nil
}
func unique(d *json.Decoder) error {
	t, e := d.Token()
	if e != nil {
		return e
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return e
			}
			s, ok := k.(string)
			if !ok || seen[s] {
				return errors.New("duplicate key")
			}
			seen[s] = true
			if e := unique(d); e != nil {
				return e
			}
		}
	case '[':
		for d.More() {
			if e := unique(d); e != nil {
				return e
			}
		}
	default:
		return errors.New("unexpected delimiter")
	}
	_, e = d.Token()
	return e
}
func Frame(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, errors.New("encode frame failed")
	}
	if len(b)+1 > MaxFrame {
		return nil, errors.New("frame exceeds limit")
	}
	return append(b, '\n'), nil
}
