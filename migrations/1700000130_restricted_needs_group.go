package migrations

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

// A restricted page with no groups is for admins only.
//
// The rules from migration 1700000090 compare the page's groups with the
// reader's. When both have none, PocketBase compares empty with empty and
// that is a match, so such a page was open to every user without a group and
// to anonymous visitors, even with require_login on. A page gets into that
// state when it is saved as restricted without groups, or when its last
// group is deleted. Now the page must have a group for the comparison to
// count.
//
// Only this condition is replaced, so changes made to the rules in the
// PocketBase admin UI stay.
const (
	restrictedOld = `(access = "restricted" && groups.id ?= @request.auth.groups.id)`
	restrictedNew = `(access = "restricted" && groups:length > 0 && groups.id ?= @request.auth.groups.id)`
)

func init() {
	replace := func(app core.App, from, to string) error {
		docs, err := app.FindCollectionByNameOrId("documents")
		if err != nil {
			return err
		}
		for _, rule := range []*string{docs.ListRule, docs.ViewRule, docs.UpdateRule, docs.DeleteRule} {
			if rule != nil {
				*rule = strings.ReplaceAll(*rule, from, to)
			}
		}
		return app.Save(docs)
	}
	m.Register(func(app core.App) error {
		return replace(app, restrictedOld, restrictedNew)
	}, func(app core.App) error {
		return replace(app, restrictedNew, restrictedOld)
	})
}
