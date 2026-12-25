package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// RegisterBacklinks wires GET /api/wiki/backlinks?path=... onto the app
// router: the pages whose text links to the page at path.
//
// Like search, it queries documents directly, so the collection rules do NOT
// apply and each page is checked with canView. The page at path itself is not
// looked up: the answer depends only on pages the caller can already read, so
// it does not reveal whether a page they cannot read exists.
func RegisterBacklinks(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/wiki/backlinks", handleBacklinks)
		return se.Next()
	})
}

type backlink struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Title string `json:"title"`
}

type backlinksResponse struct {
	Pages []backlink `json:"pages"`
}

func handleBacklinks(e *core.RequestEvent) error {
	path := normalizePath(e.Request.URL.Query().Get("path"))

	q := e.App.RecordQuery("documents").
		AndWhere(dbx.Not(dbx.HashExp{"path": path})).
		OrderBy("title ASC", "path ASC")
	// Narrow the scan to pages that contain the last part of the path, which
	// any link to it does. A part that a URL may spell in another way (a
	// space as %20) can't be matched as text, so then every page is read.
	if last := path[strings.LastIndex(path, "/")+1:]; url.PathEscape(last) == last {
		q = q.AndWhere(dbx.NewExp("instr(body, {:last}) > 0", dbx.Params{"last": last}))
	}
	var docs []*core.Record
	if err := q.All(&docs); err != nil {
		return e.InternalServerError("Failed to load documents.", err)
	}

	pages := []backlink{}
	for _, d := range docs {
		if !linksTo(d.GetString("body"), d.GetString("path"), path) {
			continue
		}
		ok, err := canView(e, d)
		if err != nil {
			return e.InternalServerError("Failed to check access.", err)
		}
		if ok {
			pages = append(pages, backlink{ID: d.Id, Path: d.GetString("path"), Title: d.GetString("title")})
		}
	}
	return e.JSON(http.StatusOK, backlinksResponse{Pages: pages})
}

// inlineLink matches the address of a markdown link: [text](address "title").
// It also matches images, whose addresses are never under /doc/, and links
// shown inside code blocks.
var inlineLink = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)`)

// linksTo reports whether body, the text of the page at from, links to the
// page at target. Addresses resolve as in the browser: /doc/a/b, with or
// without a #heading, or relative to the page the link is on.
func linksTo(body, from, target string) bool {
	base := &url.URL{Path: "/doc/" + from}
	for _, m := range inlineLink.FindAllStringSubmatch(body, -1) {
		if strings.HasPrefix(m[1], "#") {
			continue // a heading on the same page
		}
		u, err := base.Parse(m[1])
		if err != nil || u.Scheme != "" || u.Host != "" {
			continue // not a link inside the wiki
		}
		// "/" is the homepage, as is "/doc/".
		slug, ok := strings.CutPrefix(u.Path, "/doc/")
		if (ok || u.Path == "/") && normalizePath(slug) == target {
			return true
		}
	}
	return false
}
