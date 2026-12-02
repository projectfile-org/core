// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

package projectfile_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"kiota.ch/projectfile/core/v2/internal/projectfile"
)

// TestReadFromURLMergesNestedIncludes reads an owner document whose own include fills a field it leaves out.
func TestReadFromURLMergesNestedIncludes(t *testing.T) {
	isolateCache(t)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owner.yaml":
			_, _ = w.Write([]byte("includes:\n  - " + srv.URL + "/ns.yaml\nidentity:\n  name: i2p\n"))
		case "/ns.yaml":
			_, _ = w.Write([]byte("identity:\n  namespace: me.dbuho.f5m\n  name: wrong\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	doc, err := projectfile.ReadFromURL(srv.URL+"/owner.yaml", projectfile.ReadOptions{})
	require.NoError(t, err)
	assert.Equal(t, "i2p", doc.Identity.Name, "the document wins over its own include")
	assert.Equal(t, "me.dbuho.f5m", doc.Identity.Namespace, "a nested include fills what the document leaves out")
}

// TestReadFromURLRefusesAPath keeps a local path out: an owner document is always published.
func TestReadFromURLRefusesAPath(t *testing.T) {
	_, err := projectfile.ReadFromURL("projectfile.yaml", projectfile.ReadOptions{})
	require.ErrorContains(t, err, "not an http(s) URL")
}

// TestReadFromURLFailsOnNotFound surfaces a missing owner document instead of an empty one.
func TestReadFromURLFailsOnNotFound(t *testing.T) {
	isolateCache(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	_, err := projectfile.ReadFromURL(srv.URL+"/gone.yaml", projectfile.ReadOptions{})
	require.Error(t, err)
}

// TestReadFromURLOfflineUncachedFails never answers an empty document for a URL it could not read.
func TestReadFromURLOfflineUncachedFails(t *testing.T) {
	isolateCache(t)
	_, err := projectfile.ReadFromURL("https://example.com/never.yaml", projectfile.ReadOptions{Offline: true})
	require.ErrorContains(t, err, "nothing fetched")
}
