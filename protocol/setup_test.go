// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package protocol

import (
	"context"
	"encoding/json"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestDescribeSetupDoesNotInitialize(t *testing.T) {
	for _, version := range []int{1, 99} {
		t.Run(strconvID(version), func(t *testing.T) {
			host, child := net.Pipe()
			defer host.Close()
			host.SetDeadline(time.Now().Add(5 * time.Second))
			var initialized atomic.Bool
			done := make(chan error, 1)
			go func() {
				done <- ServeDescribed(context.Background(), child, child, "fixture", map[string]any{"version": 1, "name": "fixture", "forms": []any{}}, func(context.Context, json.RawMessage) (*Backend, error) { initialized.Store(true); return nil, nil })
			}()
			params, _ := json.Marshal(map[string]int{"version": version})
			frame, e := Frame(Request{JSONRPC: "2.0", ID: "1", Method: "plugin.describe_setup", Params: params, Deadline: time.Now().Add(3 * time.Second).UnixMilli()})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = host.Write(frame); e != nil {
				t.Fatal(e)
			}
			var response Response
			e = json.NewDecoder(host).Decode(&response)
			if version == 1 && (e != nil || response.ID != "1" || response.Error != nil) {
				t.Fatal("missing descriptor", e)
			}
			if version != 1 && e == nil {
				t.Fatal("accepted wrong setup version")
			}
			select {
			case e := <-done:
				if version == 1 && e != nil {
					t.Fatal(e)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("descriptor server hung")
			}
			if initialized.Load() {
				t.Fatal("descriptor initialized backend")
			}
		})
	}
}
