// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package setup defines declarative, pre-authentication connector setup forms.
// It contains no process launcher, configuration writer or credential store.
package setup

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Version = 1

var fieldIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func ValidID(s string) bool { return identifier.MatchString(s) }

type Field struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"` // text, url, secret
	Required bool   `json:"required"`
}
type Form struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	Fields []Field `json:"fields"`
}
type Descriptor struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Label   string `json:"label"`
	Forms   []Form `json:"forms"`
}

func label(s string) bool {
	return len(s) > 0 && len(s) <= 160 && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}
func (d Descriptor) Validate() error {
	if d.Version != Version || !ValidID(d.Name) || !label(d.Label) || len(d.Forms) == 0 || len(d.Forms) > 8 {
		return errors.New("invalid setup descriptor")
	}
	forms := map[string]bool{}
	for _, f := range d.Forms {
		if !ValidID(f.ID) || forms[f.ID] || !label(f.Label) || len(f.Fields) == 0 || len(f.Fields) > 8 {
			return errors.New("invalid setup form")
		}
		forms[f.ID] = true
		fields := map[string]bool{}
		for _, v := range f.Fields {
			if !fieldIdentifier.MatchString(v.Name) || fields[v.Name] || !label(v.Label) || (v.Type != "text" && v.Type != "url" && v.Type != "secret") {
				return errors.New("invalid setup field")
			}
			fields[v.Name] = true
		}
	}
	return nil
}

// Values rejects unknown fields and secret/public confusion without echoing input.
func (d Descriptor) Values(form string, public, secrets map[string]string) (map[string]string, error) {
	if e := d.Validate(); e != nil {
		return nil, e
	}
	for _, f := range d.Forms {
		if f.ID == form {
			out := map[string]string{}
			known := map[string]bool{}
			for _, field := range f.Fields {
				known[field.Name] = true
				value, p := public[field.Name]
				secret, s := secrets[field.Name]
				if field.Type == "secret" {
					if p {
						return nil, errors.New("secret must use a protected input")
					}
					value = secret
				} else if s {
					return nil, errors.New("public field supplied as a secret")
				}
				if field.Required && value == "" {
					return nil, errors.New("required setup field missing")
				}
				if len(value) > 16384 || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
					return nil, errors.New("invalid setup value")
				}
				if field.Type != "secret" && strings.ContainsFunc(value, unicode.IsControl) {
					return nil, errors.New("invalid public setup value")
				}
				if field.Type == "url" && value != "" {
					u, e := url.Parse(value)
					if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
						return nil, errors.New("invalid service URL")
					}
				}
				if value != "" {
					out[field.Name] = value
				}
			}
			for k := range public {
				if !known[k] {
					return nil, errors.New("unknown setup field")
				}
			}
			for k := range secrets {
				if !known[k] {
					return nil, errors.New("unknown secret field")
				}
			}
			return out, nil
		}
	}
	return nil, errors.New("unknown setup form")
}
