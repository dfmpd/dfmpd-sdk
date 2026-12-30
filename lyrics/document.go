// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package lyrics

import (
	"errors"
	"github.com/dfmpd/dfmpd-sdk/protocol"
	"unicode/utf8"
)

// Document validation retains parallel layers and exact UTF-8 cue offsets. It
// never aligns translations or pronunciation by guessed line/word correspondence.
func (d *Document) UnmarshalJSON(data []byte) error {
	type plain Document
	var v plain
	if len(data) > MaxDocument {
		return errors.New("lyrics document exceeds limit")
	}
	if e := protocol.Decode(data, &v, "subject", "enhanced", "layers"); e != nil {
		return e
	}
	if len(v.Layers) > 64 {
		return errors.New("lyrics layer limit")
	}
	lines := 0
	for _, layer := range v.Layers {
		if layer.Kind == "" || len(layer.Kind) > 64 || len(layer.Language) > 128 || len(layer.Agents) > 128 {
			return errors.New("invalid lyrics layer")
		}
		lines += len(layer.Lines) + len(layer.CueLines)
		if lines > 20000 {
			return errors.New("lyrics line limit")
		}
		for _, line := range layer.Lines {
			if line.Start != nil && *line.Start < 0 || line.End != nil && (*line.End < 0 || line.Start != nil && *line.End < *line.Start) {
				return errors.New("invalid lyrics timing")
			}
		}
		ids := map[string]bool{}
		for _, agent := range layer.Agents {
			if agent.ID == "" || ids[agent.ID] || len(agent.ID) > 256 || len(agent.Name) > 1024 {
				return errors.New("invalid lyrics agent")
			}
			ids[agent.ID] = true
		}
		for _, line := range layer.CueLines {
			if line.Index < 0 || line.Index >= len(layer.Lines) || len(line.Cues) > 4096 || line.Start != nil && *line.Start < 0 || line.End != nil && (*line.End < 0 || line.Start != nil && *line.End < *line.Start) {
				return errors.New("invalid cue line")
			}
			for _, cue := range line.Cues {
				if cue.Start < 0 || cue.End != 0 && cue.End < cue.Start || cue.ByteStart < 0 || cue.ByteEnd < cue.ByteStart || cue.ByteEnd >= len(line.Value) || !utf8.ValidString(line.Value[cue.ByteStart:cue.ByteEnd+1]) {
					return errors.New("invalid cue range")
				}
			}
		}
	}
	*d = Document(v)
	return nil
}
