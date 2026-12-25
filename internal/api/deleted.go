package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// RegisterDeleted wires the admin-only endpoints for deleted pages:
//
//	GET  /api/wiki/deleted               the pages that can be restored
//	POST /api/wiki/deleted/{id}/restore  bring one back; id is the page's record id
//
// There is no trash collection. pb-audit stores the whole page when it is
// deleted (main.go lists "documents" in SnapshotCollections), so a page can
// be restored for as long as the audit log keeps that row.
func RegisterDeleted(app core.App) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/wiki/deleted", handleDeleted).Bind(apis.RequireAuth("users"))
		se.Router.POST("/api/wiki/deleted/{id}/restore", handleRestoreDeleted).Bind(apis.RequireAuth("users"))
		return se.Next()
	})
}

// deletedLimit caps the list, newest first.
const deletedLimit = 500

type deletedPage struct {
	ID        string `db:"id" json:"id"`
	Path      string `db:"path" json:"path"`
	Title     string `db:"title" json:"title"`
	Deleted   string `db:"deleted" json:"deleted"`
	DeletedBy string `db:"deleted_by" json:"deleted_by"` // "" when not known
	PathTaken bool   `db:"path_taken" json:"path_taken"` // another page has the path now
}

type deletedResponse struct {
	Pages []deletedPage `json:"pages"`
}

func handleDeleted(e *core.RequestEvent) error {
	if err := requireAdmin(e); err != nil {
		return err
	}

	// A page can be deleted, restored and deleted again: take its last
	// delete, and only if the page is gone now. The user is on the
	// delete_request row, written just before the delete; the delete row
	// itself has none (see handleHistory).
	pages := []deletedPage{}
	err := e.App.DB().NewQuery(`
		SELECT d.record_id AS id, d.timestamp AS deleted,
		       COALESCE(json_extract(d.before_changes, '$.path'), '') AS path,
		       COALESCE(json_extract(d.before_changes, '$.title'), '') AS title,
		       COALESCE(NULLIF(u.name, ''), u.email, '') AS deleted_by,
		       EXISTS (SELECT 1 FROM documents p
		               WHERE p.path = COALESCE(json_extract(d.before_changes, '$.path'), '')) AS path_taken
		FROM audit_logs d
		LEFT JOIN users u ON u.id = (
			SELECT r.user FROM audit_logs r
			WHERE r.record_id = d.record_id AND r.collection_name = 'documents'
			  AND r.event_type = 'delete_request' AND r.timestamp <= d.timestamp
			ORDER BY r.timestamp DESC LIMIT 1)
		WHERE d.collection_name = 'documents' AND d.event_type = 'delete'
		  AND json_extract(d.before_changes, '$.id') IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM documents p WHERE p.id = d.record_id)
		  AND NOT EXISTS (
			SELECT 1 FROM audit_logs l
			WHERE l.record_id = d.record_id AND l.collection_name = 'documents'
			  AND l.event_type = 'delete' AND l.timestamp > d.timestamp)
		ORDER BY d.timestamp DESC
		LIMIT {:lim}`).
		Bind(dbx.Params{"lim": deletedLimit}).
		All(&pages)
	if err != nil {
		return e.InternalServerError("Failed to load deleted pages.", err)
	}
	return e.JSON(http.StatusOK, deletedResponse{Pages: pages})
}

func handleRestoreDeleted(e *core.RequestEvent) error {
	if err := requireAdmin(e); err != nil {
		return err
	}
	id := e.Request.PathValue("id")

	existing, err := e.App.FindAllRecords("documents", dbx.HashExp{"id": id})
	if err != nil {
		return e.InternalServerError("Failed to load document.", err)
	}
	if len(existing) > 0 {
		return e.BadRequestError("This page is not deleted.", nil)
	}

	row := &core.Record{}
	err = e.App.RecordQuery("audit_logs").
		AndWhere(dbx.HashExp{"collection_name": "documents", "event_type": "delete", "record_id": id}).
		OrderBy("timestamp DESC").
		Limit(1).
		One(row)
	if errors.Is(err, sql.ErrNoRows) {
		return e.NotFoundError("", nil)
	}
	if err != nil {
		return e.InternalServerError("Failed to load the deleted page.", err)
	}
	var snapshot map[string]any
	if err := json.Unmarshal(jsonRaw(row, "before_changes"), &snapshot); err != nil || snapshot == nil {
		return e.NotFoundError("The content of this page was not kept.", err)
	}

	doc, err := recordFromSnapshot(e.App, snapshot)
	if err != nil {
		return e.InternalServerError("Failed to read the deleted page.", err)
	}
	doc.Set("updated_by", e.Auth.Id)

	path := doc.GetString("path")
	taken, err := e.App.FindAllRecords("documents", dbx.HashExp{"path": path})
	if err != nil {
		return e.InternalServerError("Failed to check the path.", err)
	}
	if len(taken) > 0 {
		return e.BadRequestError("Another page now uses this path. Move or rename that page first.", nil)
	}

	// The create hook gives the page its images back: deleting it left them
	// without an owner (see internal/hooks/assets.go).
	if err := e.App.Save(doc); err != nil {
		return e.BadRequestError("Failed to restore the page.", err)
	}
	return e.JSON(http.StatusOK, map[string]string{"path": path})
}

// recordFromSnapshot builds a new, unsaved document from an audit snapshot.
// It keeps the record id, which ties the page to its history, and the
// original `created` date.
func recordFromSnapshot(app core.App, snapshot map[string]any) (*core.Record, error) {
	coll, err := app.FindCollectionByNameOrId("documents")
	if err != nil {
		return nil, err
	}
	doc := core.NewRecord(coll)
	for _, name := range coll.Fields.FieldNames() {
		if v, ok := snapshot[name]; ok {
			doc.Set(name, v)
		}
	}
	// Set ignores autodate fields; SetRaw is how PocketBase takes a given date.
	if created, err := types.ParseDateTime(snapshot["created"]); err == nil && !created.IsZero() {
		doc.SetRaw("created", created)
	}

	// Never bring a page back more open than it was. A page deleted before
	// pages had an `access` field gets no guess from its parent page, and a
	// group deleted since is dropped (saving would fail on it). A restricted
	// page left with no groups is for admins only.
	if doc.GetString("access") == "" {
		doc.Set("access", "restricted")
	}
	groups, err := app.FindRecordsByIds("groups", doc.GetStringSlice("groups"))
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(groups))
	for i, g := range groups {
		ids[i] = g.Id
	}
	doc.Set("groups", ids)
	return doc, nil
}
