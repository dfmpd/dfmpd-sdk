// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package protocol

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

type Handler func(context.Context, json.RawMessage) (any, error)

// Backend belongs to one configured instance. Handlers may run concurrently;
// implementations serialize their own conflicting operations. Close is called
// once after handlers finish, or with cancellation after the shutdown budget.
type Backend struct {
	Categories map[string]Capability
	Handlers   map[string]Handler
	Close      func(context.Context) error
}
type Factory func(context.Context, json.RawMessage) (*Backend, error)

// Serve owns the streams. The executable MUST exit when Serve returns: an
// uncooperative in-process handler cannot be forcibly stopped by Go.
func Serve(parent context.Context, in io.ReadCloser, out io.WriteCloser, name string, open Factory) (err error) {
	return ServeDescribed(parent, in, out, name, nil, open)
}

// ServeDescribed optionally exposes a bounded, one-shot descriptor before authentication.
// The backend factory is never called for plugin.describe_setup.
func ServeDescribed(parent context.Context, in io.ReadCloser, out io.WriteCloser, name string, descriptor any, open Factory) (err error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer in.Close()
	defer out.Close()
	stop := context.AfterFunc(ctx, func() { in.Close(); out.Close() })
	defer stop()
	reader := bufio.NewReaderSize(in, MaxFrame)
	startup, endStartup := context.WithTimeout(ctx, StartupTimeout)
	defer endStartup()
	stopStartup := context.AfterFunc(startup, func() { in.Close() })
	defer stopStartup()
	line, e := reader.ReadSlice('\n')
	if e != nil {
		return errors.New("initialize stream failed")
	}
	var req Request
	var init Initialization
	if Decode(line, &req) == nil && req.Method == "plugin.describe_setup" {
		var p struct {
			Version int `json:"version"`
		}
		if Decode(req.Params, &p, "version") != nil || p.Version != 1 || descriptor == nil || time.Now().UnixMilli() >= req.Deadline {
			return errors.New("setup descriptor unsupported")
		}
		descriptionCtx, endDescription := requestContext(startup, req.Deadline, StartupTimeout)
		defer endDescription()
		interruptDescription := context.AfterFunc(descriptionCtx, func() { in.Close(); out.Close() })
		defer interruptDescription()
		result, e := json.Marshal(descriptor)
		if e != nil {
			return errors.New("invalid setup descriptor")
		}
		data, e := Frame(Response{JSONRPC: "2.0", ID: req.ID, Result: result})
		if e != nil {
			return e
		}
		_, e = io.Copy(out, bytes.NewReader(data))
		return e
	}
	if Decode(line, &req) != nil || req.Method != "plugin.initialize" || Decode(req.Params, &init) != nil {
		return errors.New("invalid initialization")
	}
	callCtx, endCall := requestContext(startup, req.Deadline, StartupTimeout)
	type opened struct {
		b *Backend
		e error
	}
	ready := make(chan opened)
	go func() {
		b, e := open(callCtx, init.Settings)
		select {
		case ready <- opened{b, e}:
		case <-callCtx.Done():
			if b != nil && b.Close != nil {
				cleanup, done := context.WithTimeout(context.Background(), ShutdownTimeout)
				defer done()
				_ = b.Close(cleanup)
			}
		}
	}()
	var backend *Backend
	select {
	case result := <-ready:
		backend, e = result.b, result.e
	case <-callCtx.Done():
		e = callCtx.Err()
	}
	endCall()
	var workers sync.WaitGroup
	defer func() {
		cancel()
		if backend == nil {
			return
		}
		cleanup, done := context.WithTimeout(context.Background(), ShutdownTimeout)
		defer done()
		finished := make(chan struct{})
		go func() { workers.Wait(); close(finished) }()
		select {
		case <-finished:
		case <-cleanup.Done():
		}
		if backend.Close != nil {
			closed := make(chan error, 1)
			go func() { closed <- backend.Close(cleanup) }()
			select {
			case e := <-closed:
				err = errors.Join(err, e)
			case <-cleanup.Done():
				err = errors.Join(err, cleanup.Err())
			}
		}
	}()
	var writer sync.Mutex
	write := func(id string, value any, callErr error) error {
		reply := Response{JSONRPC: "2.0", ID: id}
		if callErr != nil {
			portable := &Error{Code: Unavailable, Message: "connector operation failed"}
			var supplied *Error
			if errors.As(callErr, &supplied) && supplied != nil && supplied.Validate() == nil {
				portable = supplied
			} else if errors.Is(callErr, context.DeadlineExceeded) {
				portable = &Error{Code: TimedOut, Message: "request deadline exceeded"}
			} else if errors.Is(callErr, context.Canceled) {
				portable = &Error{Code: Canceled, Message: "request canceled"}
			}
			reply.Error = &RPCError{Code: -32000, Message: "Connector operation failed", Data: portable}
		} else {
			var e error
			reply.Result, e = json.Marshal(value)
			if e != nil || Decode(reply.Result, &struct{}{}) != nil {
				return errors.New("invalid handler result")
			}
		}
		data, e := Frame(reply)
		if e != nil {
			return e
		}
		writer.Lock()
		defer writer.Unlock()
		writeCtx, done := context.WithTimeout(ctx, ShutdownTimeout)
		defer done()
		interrupt := context.AfterFunc(writeCtx, func() { cancel() })
		defer interrupt()
		for len(data) > 0 {
			n, e := out.Write(data)
			if e != nil {
				return errors.New("response write failed")
			}
			if n <= 0 {
				return io.ErrShortWrite
			}
			data = data[n:]
		}
		return nil
	}
	if e != nil || backend == nil {
		if e == nil {
			e = errors.New("missing backend")
		}
		_ = write(req.ID, nil, e)
		return e
	}
	caps := Capabilities{Version: Version, Name: name, Categories: backend.Categories}
	encoded, _ := json.Marshal(caps)
	var checked Capabilities
	if Decode(encoded, &checked) != nil {
		return errors.New("invalid backend capabilities")
	}
	for category, c := range checked.Categories {
		for _, op := range c.Operations {
			if backend.Handlers[category+"."+op] == nil {
				return errors.New("missing capability handler")
			}
		}
	}
	for method, h := range backend.Handlers {
		if !checked.Supports(method) || h == nil {
			return errors.New("unadvertised handler")
		}
	}
	if e := write(req.ID, caps, nil); e != nil {
		return e
	}
	stopStartup()
	endStartup()
	type received struct {
		r Request
		e error
	}
	requests := make(chan received)
	go func() {
		for {
			line, e := reader.ReadSlice('\n')
			var r Request
			if e == nil {
				e = Decode(line, &r)
			}
			select {
			case requests <- received{r, e}:
			case <-ctx.Done():
				return
			}
			if e != nil {
				return
			}
		}
	}()
	fatal := make(chan error, 1)
	fail := func(e error) {
		select {
		case fatal <- e:
		default:
		}
		cancel()
	}
	active := make(chan struct{}, MaxConcurrent)
	var last uint64
	// Initialize consumed the first ID. IDs increase in request order; responses
	// may complete in any order and are matched by the host's pending table.
	last = parseID(req.ID)
	for {
		select {
		case e := <-fatal:
			return e
		case <-ctx.Done():
			select {
			case e := <-fatal:
				return e
			default:
				return ctx.Err()
			}
		case input := <-requests:
			if input.e != nil {
				if input.e == io.EOF {
					return nil
				}
				return errors.New("invalid request stream")
			}
			r := input.r
			if parseID(r.ID) <= last {
				return errors.New("repeated request ID")
			}
			last = parseID(r.ID)
			if r.Method == "plugin.shutdown" {
				if Decode(r.Params, &struct{}{}) != nil {
					return errors.New("invalid shutdown")
				}
				// Stop admission, then drain existing calls before acknowledgement.
				drained := make(chan struct{})
				go func() { workers.Wait(); close(drained) }()
				shutdown, done := requestContext(ctx, r.Deadline, ShutdownTimeout)
				select {
				case <-drained:
					e = nil
				case <-shutdown.Done():
					e = shutdown.Err()
				}
				done()
				if e != nil {
					_ = write(r.ID, nil, e)
					return e
				}
				return write(r.ID, Accepted{true}, nil)
			}
			h := backend.Handlers[r.Method]
			if h == nil {
				if e := write(r.ID, nil, &Error{Unsupported, "unsupported method"}); e != nil {
					return e
				}
				continue
			}
			select {
			case active <- struct{}{}:
			default:
				if e := write(r.ID, nil, &Error{Busy, "request capacity exceeded"}); e != nil {
					return e
				}
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer func() { <-active }()
				call, done := requestContext(ctx, r.Deadline, RequestTimeout)
				defer done()
				if call.Err() != nil {
					if e := write(r.ID, nil, call.Err()); e != nil {
						fail(e)
					}
					return
				}
				type result struct {
					v any
					e error
				}
				finished := make(chan result, 1)
				go func() { v, e := h(call, r.Params); finished <- result{v, e} }()
				var resultValue any
				var resultErr error
				select {
				case result := <-finished:
					resultValue, resultErr = result.v, result.e
					if call.Err() != nil {
						resultErr = call.Err()
					}
				case <-call.Done():
					resultErr = call.Err()
					timer := time.NewTimer(CancellationGrace)
					defer timer.Stop()
					select {
					case <-finished:
					case <-timer.C:
						fail(errors.New("handler ignored cancellation"))
						return
					}
				}
				if e := write(r.ID, resultValue, resultErr); e != nil {
					fail(e)
				}
			}()
		}
	}
}

func requestContext(parent context.Context, remote int64, limit time.Duration) (context.Context, context.CancelFunc) {
	deadline := time.UnixMilli(remote)
	if max := time.Now().Add(limit); deadline.After(max) {
		deadline = max
	}
	return context.WithDeadline(parent, deadline)
}
func parseID(id string) uint64 {
	var n uint64
	for _, c := range id {
		n = n*10 + uint64(c-'0')
	}
	return n
}
