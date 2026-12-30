// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWireValidation(t *testing.T) {
	valid := `{"jsonrpc":"2.0","id":"1","method":"metadata.get","params":{},"deadline_unix_ms":1}`
	for _, raw := range []string{`[]`, `null`, strings.Replace(valid, `"id":"1"`, `"id":"01"`, 1), strings.Replace(valid, `"params":{}`, `"params":null`, 1), strings.Replace(valid, `"id":"1"`, `"id":"1","id":"2"`, 1), strings.Replace(valid, `"params":{}`, `"params":{"x":1,"x":2}`, 1), valid + ` {}`} {
		var r Request
		if Decode([]byte(raw), &r) == nil {
			t.Fatalf("accepted invalid request: %s", raw)
		}
	}
	var r Request
	if e := Decode([]byte(strings.Replace(valid, `"params":{}`, `"params":{},"future":true`, 1)), &r); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"jsonrpc":"2.0","id":"1","result":{},"error":null}`, `{"jsonrpc":"2.0","id":"1","error":null}`, `{"jsonrpc":"2.0","id":"1","result":null}`, `{"jsonrpc":"2.0","id":"1","error":{"code":-32000,"message":"error"}}`} {
		var r Response
		if Decode([]byte(raw), &r) == nil {
			t.Fatalf("accepted invalid response: %s", raw)
		}
	}
	if _, e := Frame(map[string]string{"value": strings.Repeat("x", MaxFrame)}); e == nil {
		t.Fatal("unbounded frame")
	}
}

type peer struct {
	conn     net.Conn
	dec      *json.Decoder
	done     chan error
	sequence int
}

func start(t *testing.T, factory Factory) *peer {
	t.Helper()
	host, child := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	p := &peer{conn: host, dec: json.NewDecoder(host), done: make(chan error, 1)}
	go func() { p.done <- Serve(ctx, child, child, "fixture", factory) }()
	t.Cleanup(func() {
		cancel()
		host.Close()
		select {
		case <-p.done:
		case <-time.After(6 * time.Second):
			t.Error("server did not stop")
		}
	})
	host.SetDeadline(time.Now().Add(8 * time.Second))
	return p
}
func (p *peer) send(t *testing.T, method string, params any, budget time.Duration) string {
	t.Helper()
	p.sequence++
	id := strconvID(p.sequence)
	raw, _ := json.Marshal(params)
	b, e := Frame(Request{JSONRPC: "2.0", ID: id, Method: method, Params: raw, Deadline: time.Now().Add(budget).UnixMilli()})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.conn.Write(b); e != nil {
		t.Fatal(e)
	}
	return id
}
func strconvID(n int) string { b, _ := json.Marshal(n); return string(b) }
func (p *peer) response(t *testing.T) Response {
	t.Helper()
	var r Response
	if e := p.dec.Decode(&r); e != nil {
		t.Fatal(e)
	}
	return r
}
func (p *peer) init(t *testing.T) {
	p.send(t, "plugin.initialize", Initialization{Version: Version, Settings: json.RawMessage(`{"enabled":false,"number":0}`)}, time.Second*3)
	r := p.response(t)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	var c Capabilities
	if Decode(r.Result, &c) != nil || !c.Supports("metadata.get") || !c.Supports("artwork.list") {
		t.Fatal(string(r.Result))
	}
}

func TestConcurrentCategoriesAndRequestTimeout(t *testing.T) {
	started := make(chan struct{})
	released := make(chan struct{})
	var once sync.Once
	p := start(t, func(ctx context.Context, settings json.RawMessage) (*Backend, error) {
		var cfg struct {
			Enabled *bool `json:"enabled"`
			Number  *int  `json:"number"`
		}
		if Decode(settings, &cfg, "enabled", "number") != nil || cfg.Enabled == nil || *cfg.Enabled || cfg.Number == nil || *cfg.Number != 0 {
			return nil, errors.New("settings not transferred")
		}
		return &Backend{Categories: map[string]Capability{"metadata": {1, []string{"get"}}, "artwork": {1, []string{"list"}}}, Handlers: map[string]Handler{
			"metadata.get": func(ctx context.Context, _ json.RawMessage) (any, error) {
				once.Do(func() { close(started) })
				select {
				case <-released:
					return struct{}{}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
			"artwork.list": func(context.Context, json.RawMessage) (any, error) { return struct{}{}, nil },
		}}, nil
	})
	p.init(t)
	slow := p.send(t, "metadata.get", struct{}{}, time.Second)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler not started")
	}
	fast := p.send(t, "artwork.list", struct{}{}, 3*time.Second)
	r := p.response(t)
	if r.ID != fast || r.Error != nil {
		t.Fatalf("head-of-line blocking: %+v", r)
	}
	r = p.response(t)
	if r.ID != slow || r.Error == nil || r.Error.Data.Code != TimedOut {
		t.Fatalf("timeout: %+v", r)
	}
	close(released)
	p.send(t, "artwork.list", struct{}{}, time.Second)
	if r := p.response(t); r.Error != nil {
		t.Fatal("request timeout killed another category")
	}
	p.send(t, "plugin.shutdown", struct{}{}, time.Second)
	if r := p.response(t); r.Error != nil {
		t.Fatal(r.Error)
	}
}

func TestOrdinaryFailureAndSanitizedErrors(t *testing.T) {
	closed := make(chan struct{})
	p := start(t, func(context.Context, json.RawMessage) (*Backend, error) {
		return &Backend{Categories: map[string]Capability{"metadata": {1, []string{"get"}}, "artwork": {1, []string{"list"}}}, Handlers: map[string]Handler{
			"metadata.get": func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("credential=SECRET") },
			"artwork.list": func(context.Context, json.RawMessage) (any, error) {
				return nil, &Error{Code: NotFound, Message: "no image"}
			},
		}, Close: func(context.Context) error { close(closed); return nil }}, nil
	})
	p.init(t)
	p.send(t, "metadata.get", struct{}{}, time.Second)
	r := p.response(t)
	b, _ := json.Marshal(r)
	if r.Error == nil || strings.Contains(string(b), "SECRET") {
		t.Fatal(string(b))
	}
	p.send(t, "artwork.list", struct{}{}, time.Second)
	if r := p.response(t); r.Error == nil || r.Error.Data.Code != NotFound {
		t.Fatal(r)
	}
	p.send(t, "plugin.shutdown", struct{}{}, time.Second)
	p.response(t)
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("backend not closed")
	}
}

func TestInitializationFailure(t *testing.T) {
	p := start(t, func(context.Context, json.RawMessage) (*Backend, error) {
		return nil, &Error{Unauthorized, "authentication failed"}
	})
	p.send(t, "plugin.initialize", Initialization{Version: Version, Settings: json.RawMessage(`{}`)}, time.Second)
	if r := p.response(t); r.Error == nil || r.Error.Data.Code != Unauthorized {
		t.Fatal(r)
	}
}

func TestEOFClosesBackend(t *testing.T) {
	closed := make(chan struct{})
	p := start(t, func(context.Context, json.RawMessage) (*Backend, error) {
		return &Backend{Categories: map[string]Capability{"metadata": {1, []string{"get"}}, "artwork": {1, []string{"list"}}}, Handlers: map[string]Handler{"metadata.get": func(context.Context, json.RawMessage) (any, error) { return struct{}{}, nil }, "artwork.list": func(context.Context, json.RawMessage) (any, error) { return struct{}{}, nil }}, Close: func(context.Context) error { close(closed); return nil }}, nil
	})
	p.init(t)
	p.conn.Close()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("EOF leaked backend")
	}
}

func TestCapacityAndDuplicateIDs(t *testing.T) {
	started := make(chan struct{}, MaxConcurrent)
	release := make(chan struct{})
	b := func(context.Context, json.RawMessage) (*Backend, error) {
		return &Backend{Categories: map[string]Capability{"metadata": {1, []string{"get"}}, "artwork": {1, []string{"list"}}}, Handlers: map[string]Handler{
			"metadata.get": func(ctx context.Context, _ json.RawMessage) (any, error) {
				started <- struct{}{}
				select {
				case <-release:
					return struct{}{}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
			"artwork.list": func(context.Context, json.RawMessage) (any, error) { return struct{}{}, nil },
		}}, nil
	}
	p := start(t, b)
	p.init(t)
	for range MaxConcurrent {
		p.send(t, "metadata.get", struct{}{}, 5*time.Second)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("capacity fixture not started")
		}
	}
	extra := p.send(t, "artwork.list", struct{}{}, time.Second)
	r := p.response(t)
	if r.ID != extra || r.Error == nil || r.Error.Data.Code != Busy {
		t.Fatal("unbounded admission", r)
	}
	close(release)
	for range MaxConcurrent {
		if r := p.response(t); r.Error != nil {
			t.Fatal(r)
		}
	}
	// Reuse a previously accepted request ID: the session must terminate.
	p.sequence--
	p.send(t, "artwork.list", struct{}{}, time.Second)
	var response Response
	if e := p.dec.Decode(&response); e == nil {
		t.Fatal("duplicate request ID accepted")
	}
}
