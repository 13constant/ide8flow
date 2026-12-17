package backend

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type responseKey struct {
	id, role   string
	revision   int
	compressed bool
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, quality, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(coding, "gzip") {
			if _, q, ok := strings.Cut(quality, "="); ok {
				n, err := strconv.ParseFloat(strings.TrimSpace(q), 64)
				return err == nil && n > 0
			}
			return true
		}
	}
	return false
}

var compressors = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed); return w }}

func gzipBytes(data []byte) []byte {
	var buf bytes.Buffer
	w := compressors.Get().(*gzip.Writer)
	w.Reset(&buf)
	_, _ = w.Write(data)
	_ = w.Close()
	w.Reset(nil)
	compressors.Put(w)
	return buf.Bytes()
}

// Preserve already-encoded screen JSON. This avoids reconstructing every
// source string, style and layer on a project open.
func readProjectJSON(tx *sql.Tx, id, role string) ([]byte, error) {
	var meta []byte
	var count int
	if err := tx.QueryRow("SELECT screen_count,payload FROM projects WHERE id=?", id).Scan(&count, &meta); err != nil {
		return nil, err
	}
	var doc struct {
		Data struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Brief    string `json:"brief"`
			Revision int    `json:"revision"`
			Updated  string `json:"updated"`
		} `json:"data"`
	}
	if err := json.Unmarshal(meta, &doc); err != nil {
		return nil, err
	}
	header, err := json.Marshal(doc.Data)
	if err != nil {
		return nil, err
	}
	roleJSON, err := json.Marshal(role)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(`{"project":`)
	out.Write(header[:len(header)-1])
	out.WriteString(`,"screens":[`)
	seen := 0
	err = readRows(tx, "SELECT payload FROM screens WHERE project=? ORDER BY position", []any{id}, func(rows *sql.Rows) error {
		var body sql.RawBytes
		if err := rows.Scan(&body); err != nil {
			return err
		}
		// Only json.Marshal output can enter the screens table. Copy the
		// encoded payload before Next releases the driver's row buffer.
		if seen > 0 {
			out.WriteByte(',')
		} else {
			out.Grow(min(1<<20, len(body)*count))
		}
		out.Write(body)
		seen++
		return nil
	})
	if err != nil {
		return nil, err
	}
	if seen != count {
		return nil, errInvalidStore
	}
	out.WriteString(`]},"role":`)
	out.Write(roleJSON)
	out.WriteByte('}')
	return out.Bytes(), nil
}

func projectVersion(tx *sql.Tx, id, user string) (string, int, error) {
	var rec projectRecord
	var access []byte
	err := tx.QueryRow("SELECT owner,access,revision FROM projects WHERE id=?", id).Scan(&rec.Owner, &access, &rec.Data.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, notFound
	}
	if err != nil {
		return "", 0, err
	}
	if rec.Owner != user {
		if err := json.Unmarshal(access, &rec.Access); err != nil {
			return "", 0, err
		}
	}
	role := rec.role(user)
	if role == "" {
		return "", 0, notFound
	}
	return role, rec.Data.Revision, nil
}

func (a *app) getProject(w http.ResponseWriter, r *http.Request) {
	user := a.requireOwner(w, r)
	if user == "" {
		return
	}
	key := responseKey{id: r.PathValue("id"), compressed: acceptsGzip(r)}
	var body []byte
	var fresh bool
	err := a.store.db.View(func(tx *sql.Tx) error {
		var err error
		key.role, key.revision, err = projectVersion(tx, key.id, user)
		if err != nil || r.Method == http.MethodHead {
			return err
		}
		body = a.store.responses.Get(key)
		if body != nil {
			return nil
		}
		body, err = readProjectJSON(tx, key.id, key.role)
		fresh = true
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("X-Project-Role", key.role)
	w.Header().Set("X-Project-Revision", strconv.Itoa(key.revision))
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	if key.compressed {
		if fresh {
			body = gzipBytes(body)
		}
		w.Header().Set("Content-Encoding", "gzip")
	}
	if fresh {
		a.store.responses.Put(key, body)
	}
	_, _ = w.Write(body)
}
