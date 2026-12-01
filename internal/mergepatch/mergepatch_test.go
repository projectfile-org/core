// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

package mergepatch_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kiota.ch/projectfile/core/v2/internal/mergepatch"
)

// decode parses one JSON literal into the document data model.
func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal([]byte(s), &v))
	return v
}

// appendix holds every RFC 7386 Appendix A example as [target, patch, want].
const appendix = `[
	[{"a":"b"}, {"a":"c"}, {"a":"c"}],
	[{"a":"b"}, {"b":"c"}, {"a":"b","b":"c"}],
	[{"a":"b"}, {"a":null}, {}],
	[{"a":"b","b":"c"}, {"a":null}, {"b":"c"}],
	[{"a":["b"]}, {"a":"c"}, {"a":"c"}],
	[{"a":"c"}, {"a":["b"]}, {"a":["b"]}],
	[{"a":{"b":"c"}}, {"a":{"b":"d","c":null}}, {"a":{"b":"d"}}],
	[{"a":[{"b":"c"}]}, {"a":[1]}, {"a":[1]}],
	[["a","b"], ["c","d"], ["c","d"]],
	[{"a":"b"}, ["c"], ["c"]],
	[{"a":"foo"}, null, null],
	[{"a":"foo"}, "bar", "bar"],
	[{"e":null}, {"a":1}, {"e":null,"a":1}],
	[[1,2], {"a":"b","c":null}, {"a":"b"}],
	[{}, {"a":{"bb":{"ccc":null}}}, {"a":{"bb":{}}}]
]`

// TestApply_RFC7386Appendix runs every example of RFC 7386 Appendix A.
func TestApply_RFC7386Appendix(t *testing.T) {
	var cases [][3]any
	require.NoError(t, json.Unmarshal([]byte(appendix), &cases))
	require.Len(t, cases, 15)
	for i, c := range cases {
		assert.Equal(t, c[2], mergepatch.Apply(c[0], c[1]), "appendix example %d", i+1)
	}
}

// TestApply_LeavesInputsUntouched pins that a nested merge copies instead of writing through.
func TestApply_LeavesInputsUntouched(t *testing.T) {
	target := decode(t, `{"a":{"b":"c","d":"e"}}`)
	patch := decode(t, `{"a":{"b":null,"f":"g"}}`)
	mergepatch.Apply(target, patch)
	assert.Equal(t, decode(t, `{"a":{"b":"c","d":"e"}}`), target)
	assert.Equal(t, decode(t, `{"a":{"b":null,"f":"g"}}`), patch)
}
