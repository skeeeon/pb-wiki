package hooks_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// The list must name only pages the caller can read, and must not tell a
// page they cannot read apart from one that does not exist.
func TestBacklinksReturnOnlyReadablePages(t *testing.T) {
	f := newFixture(t)
	const body = "See [A](/doc/pub/a) and [F](/doc/fin/a#totals) and [S](/doc/ops/my%20page)."
	for _, p := range []struct {
		path, access string
		groups       []string
	}{
		{"links/public", "public", nil},
		{"links/private", "private", nil},
		{"links/finance", "restricted", []string{"finance"}},
	} {
		f.save(t, "documents", map[string]any{
			"path": p.path, "title": p.path, "body": body, "access": p.access, "groups": f.ids(p.groups...),
		})
	}
	// Links to itself, which is not worth listing, and mentions pub/a as text.
	f.save(t, "documents", map[string]any{
		"path": "self", "title": "self", "body": "[me](/doc/self) but /doc/pub/a is no link", "access": "public",
	})

	all := []string{"links/finance", "links/private", "links/public"}
	for _, c := range []struct {
		as, path string
		want     []string
	}{
		{"", "pub/a", []string{"links/public"}},
		{"bob", "pub/a", []string{"links/private", "links/public"}},
		{"alice", "pub/a", all},
		{"admin", "pub/a", all},
		{"admin", "/pub/a/", all},
		{"admin", "ops/my page", all}, // written as %20 in the links
		{"", "fin/a", []string{"links/public"}},
		{"admin", "self", nil},
		{"admin", "no/such/page", nil},
	} {
		code, out := f.do(t, c.as, http.MethodGet, "/api/wiki/backlinks?path="+url.QueryEscape(c.path), nil)
		pages, ok := out["pages"].([]any)
		if code != http.StatusOK || !ok {
			t.Fatalf("%q as %q: status %d %v", c.path, c.as, code, out)
		}
		var got []string
		for _, p := range pages {
			got = append(got, p.(map[string]any)["path"].(string))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q as %q: got %v, want %v", c.path, c.as, got, c.want)
		}
	}
}
