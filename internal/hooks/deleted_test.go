package hooks_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	pbaudit "github.com/skeeeon/pb-audit"
)

// newAuditedFixture is newFixture on an app that runs pb-audit, set up as in
// main.go. Deleted pages are restored from what pb-audit really stores.
func newAuditedFixture(t *testing.T) *fixture {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	o := pbaudit.DefaultOptions()
	o.SnapshotCollections = []string{"documents"}
	o.LogToConsole = false
	if err := pbaudit.Setup(app, o); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	return serve(t, app).fill(t)
}

func (f *fixture) delete(t *testing.T, as string, doc *core.Record) {
	t.Helper()
	if code, out := f.do(t, as, http.MethodDelete, "/api/collections/documents/records/"+doc.Id, nil); code != http.StatusNoContent {
		t.Fatalf("delete as %q: status %d %v", as, code, out)
	}
}

func (f *fixture) deleted(t *testing.T) []map[string]any {
	t.Helper()
	code, out := f.do(t, "admin", http.MethodGet, "/api/wiki/deleted", nil)
	pages, ok := out["pages"].([]any)
	if code != http.StatusOK || !ok {
		t.Fatalf("list deleted: status %d %v", code, out)
	}
	list := make([]map[string]any, len(pages))
	for i, p := range pages {
		list[i] = p.(map[string]any)
	}
	return list
}

func (f *fixture) restore(t *testing.T, as string, doc *core.Record) (int, map[string]any) {
	t.Helper()
	return f.do(t, as, http.MethodPost, "/api/wiki/deleted/"+doc.Id+"/restore", nil)
}

func TestRestoreBringsThePageBack(t *testing.T) {
	f := newAuditedFixture(t)
	file, err := filesystem.NewFileFromBytes([]byte("img"), "a.png")
	if err != nil {
		t.Fatal(err)
	}
	asset := f.save(t, "assets", map[string]any{"file": file})
	body := "secret ![x](/api/files/assets/" + asset.Id + "/a.png)"
	doc := f.save(t, "documents", map[string]any{
		"path": "fin/b", "title": "B", "body": body, "access": "restricted", "groups": f.ids("finance"), "nav_order": 7,
	})
	created := f.reload(t, "documents", doc.Id).GetDateTime("created")
	time.Sleep(5 * time.Millisecond) // so a new `created` would differ

	f.delete(t, "fred", doc)
	if got := f.reload(t, "assets", asset.Id).GetString("document"); got != "" {
		t.Fatalf("asset still belongs to %q after the delete", got)
	}
	list := f.deleted(t)
	if len(list) != 1 || list[0]["id"] != doc.Id || list[0]["path"] != "fin/b" || list[0]["title"] != "B" ||
		list[0]["deleted_by"] != "fred@example.com" || list[0]["path_taken"] != false {
		t.Fatalf("deleted list = %v", list)
	}

	if code, out := f.restore(t, "admin", doc); code != http.StatusOK || out["path"] != "fin/b" {
		t.Fatalf("restore: status %d %v", code, out)
	}
	got := f.reload(t, "documents", doc.Id)
	if got.GetString("body") != body || got.GetString("title") != "B" || got.GetInt("nav_order") != 7 ||
		got.GetString("access") != "restricted" || !slices.Equal(got.GetStringSlice("groups"), f.ids("finance")) {
		t.Errorf("restored page differs: %v", got.PublicExport())
	}
	if !got.GetDateTime("created").Equal(created) || !got.GetDateTime("updated").After(created) {
		t.Errorf("created %v updated %v, want created %v and a later update", got.GetDateTime("created"), got.GetDateTime("updated"), created)
	}
	if got.GetString("updated_by") != f.users["admin"].Id {
		t.Errorf("updated_by = %q, want the admin", got.GetString("updated_by"))
	}
	if owner := f.reload(t, "assets", asset.Id).GetString("document"); owner != doc.Id {
		t.Errorf("asset belongs to %q, want the restored page", owner)
	}
	if list := f.deleted(t); len(list) != 0 {
		t.Errorf("still listed after the restore: %v", list)
	}
	if code, _ := f.restore(t, "admin", doc); code != http.StatusBadRequest {
		t.Errorf("second restore: status %d, want 400", code)
	}

	// Deleted again: listed once, by its last delete.
	f.delete(t, "admin", got)
	if list := f.deleted(t); len(list) != 1 || list[0]["deleted_by"] != "admin@example.com" {
		t.Errorf("after a second delete: %v", list)
	}
}

func TestRestoreNeverOpensAPage(t *testing.T) {
	f := newAuditedFixture(t)

	// The only group is gone: admins only, not everyone.
	f.delete(t, "admin", f.docs["fin/a"])
	if err := f.app.Delete(f.reload(t, "groups", f.groups["finance"])); err != nil {
		t.Fatal(err)
	}
	if code, out := f.restore(t, "admin", f.docs["fin/a"]); code != http.StatusOK {
		t.Fatalf("restore: status %d %v", code, out)
	}
	got := f.reload(t, "documents", f.docs["fin/a"].Id)
	if got.GetString("access") != "restricted" || len(got.GetStringSlice("groups")) != 0 {
		t.Errorf("access %q groups %v, want restricted with none", got.GetString("access"), got.GetStringSlice("groups"))
	}
	if n := f.listTotal(t, "bob", `path = "fin/a"`); n != 0 {
		t.Error("a viewer can read the restored page")
	}

	// Deleted before pages had an access field.
	f.delete(t, "admin", f.docs["team/a"])
	if _, err := f.app.DB().NewQuery(
		"UPDATE audit_logs SET before_changes = json_remove(before_changes, '$.access') WHERE event_type = 'delete'",
	).Execute(); err != nil {
		t.Fatal(err)
	}
	if code, out := f.restore(t, "admin", f.docs["team/a"]); code != http.StatusOK {
		t.Fatalf("restore: status %d %v", code, out)
	}
	if a := f.reload(t, "documents", f.docs["team/a"].Id).GetString("access"); a != "restricted" {
		t.Errorf("access %q, want restricted", a)
	}
}

func TestRestoreRefusesATakenPath(t *testing.T) {
	f := newAuditedFixture(t)
	f.delete(t, "admin", f.docs["pub/a"])
	newer := f.save(t, "documents", map[string]any{"path": "pub/a", "title": "newer", "body": "new", "access": "public"})
	if list := f.deleted(t); len(list) != 1 || list[0]["path_taken"] != true {
		t.Errorf("deleted list = %v, want path_taken", list)
	}
	if code, _ := f.restore(t, "admin", f.docs["pub/a"]); code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", code)
	}
	if got := f.reload(t, "documents", newer.Id).GetString("body"); got != "new" {
		t.Errorf("the newer page changed: %q", got)
	}
}

func TestDeletedPagesAreForAdmins(t *testing.T) {
	f := newAuditedFixture(t)
	f.delete(t, "admin", f.docs["pub/a"])
	for _, as := range []string{"", "bob", "erin"} {
		if code, out := f.do(t, as, http.MethodGet, "/api/wiki/deleted", nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("list as %q: status %d %v", as, code, out)
		}
		if code, out := f.restore(t, as, f.docs["pub/a"]); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("restore as %q: status %d %v", as, code, out)
		}
	}
	if code, _ := f.do(t, "admin", http.MethodPost, "/api/wiki/deleted/nosuchpage12345/restore", nil); code != http.StatusNotFound {
		t.Errorf("unknown page: status %d, want 404", code)
	}
}
