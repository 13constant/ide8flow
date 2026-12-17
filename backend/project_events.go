package backend

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Only send version and access metadata. The normal authenticated project
// endpoint supplies the document on demand. Never hold a reader while idle.
func (a *app) projectEvents(w http.ResponseWriter, r *http.Request) {
	user := a.requireOwner(w, r)
	if user == "" {
		return
	}
	id := r.PathValue("id")
	changed, unsubscribe := a.store.db.Subscribe(id)
	defer unsubscribe()
	ctl := http.NewResponseController(w)
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	first := true
	for {
		var role string
		var revision int
		err := a.store.db.View(func(tx *sql.Tx) error {
			var err error
			role, revision, err = projectVersion(tx, id, user)
			return err
		})
		if first {
			if err != nil {
				fail(w, err)
				return
			}
			if r.Method == http.MethodHead {
				return
			}
			first = false
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("X-Accel-Buffering", "no")
		}
		_ = ctl.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err != nil {
			if errors.Is(err, notFound) {
				_, _ = fmt.Fprint(w, "event: revoked\ndata: {}\n\n")
				_ = ctl.Flush()
			}
			return
		}
		if _, err := fmt.Fprintf(w, "data: {\"revision\":%d,\"role\":%q}\n\n", revision, role); err != nil || ctl.Flush() != nil {
			return
		}
		_ = ctl.SetWriteDeadline(time.Time{})
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		case <-changed:
		}
		if current, _ := a.owner(r); current != user {
			_ = ctl.SetWriteDeadline(time.Now().Add(10 * time.Second))
			_, _ = fmt.Fprint(w, "event: revoked\ndata: {}\n\n")
			_ = ctl.Flush()
			return
		}
	}
}
