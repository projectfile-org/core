// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

package spdx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWriteCacheFileIsAtomic pins that a reader never sees a truncated file.
func TestWriteCacheFileIsAtomic(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "nested", "MIT.txt")

	require.NoError(t, writeCacheFile(dst, []byte("first")))
	body, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "first", string(body))

	require.NoError(t, writeCacheFile(dst, []byte("second")))
	body, err = os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, "second", string(body))

	tmps, err := filepath.Glob(filepath.Join(dir, "nested", "*.tmp"))
	require.NoError(t, err)
	assert.Empty(t, tmps, "a successful write leaves no temp file")

	info, err := os.Stat(dst)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
}

// TestWriteCacheFileFailureLeavesNoPartial pins that a failed write reports the error and creates nothing.
func TestWriteCacheFileFailureLeavesNoPartial(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o644))

	target := filepath.Join(blocker, "MIT.txt")
	assert.Error(t, writeCacheFile(target, []byte("data")))
	assert.NoFileExists(t, target)
}
