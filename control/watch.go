// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

// Watch owns a dedicated subscription connection. It never replays commands
// or reconnects implicitly. Reconnect obtains a new initial snapshot.
func Watch(ctx context.Context, socket string, consume func(json.RawMessage) error) (err error) {
	conn, e := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if e != nil {
		return errors.New("connect subscription failed")
	}
	defer conn.Close()
	ready, readyCancel := context.WithTimeout(ctx, 5*time.Second)
	defer readyCancel()
	readyStop := context.AfterFunc(ready, func() { conn.Close() })
	defer readyStop()
	first := true
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer func() {
		if err != nil && first && ready.Err() != nil {
			err = ready.Err()
		}
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
	}()
	request := []byte(`{"jsonrpc":"2.0","id":"watch-1","method":"player.subscribe","params":{}}` + "\n")
	for len(request) > 0 {
		n, e := conn.Write(request)
		if e != nil {
			return e
		}
		if n <= 0 {
			return errors.New("empty subscription write")
		}
		request = request[n:]
	}
	reader := bufio.NewReaderSize(conn, MaxMessageBytes)
	line, e := reader.ReadSlice('\n')
	if e != nil {
		return e
	}
	var ack struct {
		JSONRPC string `json:"jsonrpc"`
		ID      string `json:"id"`
		Result  *struct {
			Subscribed bool `json:"subscribed"`
		} `json:"result"`
		Error *RPCError `json:"error"`
	}
	if json.Unmarshal(line, &ack) != nil || ack.JSONRPC != "2.0" || ack.ID != "watch-1" {
		return errors.New("invalid subscription acknowledgement")
	}
	if ack.Error != nil {
		return ack.Error
	}
	if ack.Result == nil || !ack.Result.Subscribed {
		return errors.New("subscription rejected")
	}
	for {
		line, e := reader.ReadSlice('\n')
		if e != nil {
			return e
		}
		var event struct {
			JSONRPC string          `json:"jsonrpc"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if json.Unmarshal(line, &event) != nil || event.JSONRPC != "2.0" || event.Method != "player.changed" || len(event.Params) == 0 {
			return errors.New("invalid player notification")
		}
		if first {
			readyStop()
			first = false
			readyCancel()
		}
		if e := consume(event.Params); e != nil {
			return e
		}
	}
}
