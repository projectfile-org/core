// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

// Package mergepatch applies an RFC 7386 JSON merge patch to a decoded document value.
package mergepatch

import "kiota.ch/projectfile/core/v2/internal/genlog"

// Apply returns target with patch merged over it per RFC 7386, leaving both inputs untouched.
func Apply(target, patch any) any {
	fields, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	base, _ := target.(map[string]any)
	out := make(map[string]any, len(base)+len(fields))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range fields {
		_, present := out[k]
		genlog.Debug("merge patch field", "field", k, "delete", v == nil, "present", present)
		if v == nil {
			delete(out, k)
			continue
		}
		out[k] = Apply(out[k], v)
	}
	return out
}
