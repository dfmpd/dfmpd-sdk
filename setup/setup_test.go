// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package setup

import (
	"strings"
	"testing"
)

func fixture() Descriptor {
	return Descriptor{Version: 1, Name: "fixture", Label: "Fixture", Forms: []Form{{ID: "password", Label: "Password", Fields: []Field{{Name: "server", Label: "Server", Type: "url", Required: true}, {Name: "password", Label: "Password", Type: "secret", Required: true}}}}}
}
func TestSetupValues(t *testing.T) {
	d := fixture()
	if e := d.Validate(); e != nil {
		t.Fatal(e)
	}
	good := map[string]string{"server": "https://example.invalid/music"}
	secret := map[string]string{"password": "PRIVATE_VALUE"}
	v, e := d.Values("password", good, secret)
	if e != nil || v["password"] != "PRIVATE_VALUE" {
		t.Fatal("valid form rejected")
	}
	for _, tc := range []struct{ p, s map[string]string }{
		{map[string]string{"server": "https://example.invalid", "password": "PRIVATE_VALUE"}, secret},
		{map[string]string{"server": "https://user:PRIVATE_VALUE@example.invalid"}, secret},
		{map[string]string{"server": "https://example.invalid?token=PRIVATE_VALUE"}, secret},
		{map[string]string{"server": "file:///tmp/foo"}, secret},
		{map[string]string{"server": "https://example.invalid", "unknown": "PRIVATE_VALUE"}, secret},
		{good, map[string]string{"password": ""}},
		{good, map[string]string{"password": "PRIVATE_VALUE", "other": "PRIVATE_VALUE"}},
	} {
		if _, e := d.Values("password", tc.p, tc.s); e == nil || strings.Contains(e.Error(), "PRIVATE_VALUE") {
			t.Fatal("invalid input accepted or disclosed")
		}
	}
}
func TestInvalidDescriptors(t *testing.T) {
	for _, mutate := range []func(*Descriptor){func(d *Descriptor) { d.Version = 99 }, func(d *Descriptor) { d.Forms = append(d.Forms, d.Forms[0]) }, func(d *Descriptor) { d.Forms[0].Fields[0].Type = "script" }, func(d *Descriptor) { d.Label = "bad\x1b[31m" }, func(d *Descriptor) { d.Forms[0].Fields = append(d.Forms[0].Fields, d.Forms[0].Fields[0]) }} {
		d := fixture()
		mutate(&d)
		if d.Validate() == nil {
			t.Fatal("invalid descriptor accepted")
		}
	}
}
