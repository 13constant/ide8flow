package backend

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
)

type grant struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Permission string    `json:"permission"`
	Label      string    `json:"label"`
	SecretHash string    `json:"secretHash,omitempty"`
	Member     string    `json:"member,omitempty"`
	Expires    time.Time `json:"expires"`
}

type grantView struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Permission string    `json:"permission"`
	Label      string    `json:"label"`
	Status     string    `json:"status"`
	Expires    time.Time `json:"expires"`
}

type change struct {
	Revision int       `json:"revision"`
	Source   string    `json:"source"`
	Actor    string    `json:"actor"`
	Summary  string    `json:"summary"`
	At       time.Time `json:"at"`
}

var denied = apiError{http.StatusForbidden, "This project grants view access only."}
var invalidKey = apiError{http.StatusUnauthorized, "This agent key is invalid, expired, or revoked."}
var invalidInvite = apiError{http.StatusNotFound, "This invitation has expired, been revoked, or already been used."}

func (r projectRecord) role(user string) string {
	if user == "" {
		return ""
	}
	if user == r.Owner {
		return "owner"
	}
	for _, item := range r.Access {
		if item.Kind == "human" && item.Member == user {
			return item.Permission
		}
	}
	return ""
}

func grantDigest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func lookupGrant(data snapshot, raw, kind string) (string, int, bool) {
	id, secret, ok := strings.Cut(raw, ".")
	if !ok || len(id) != 48 || len(secret) != 48 {
		return "", 0, false
	}
	digest := grantDigest(secret)
	for pid, record := range data.Projects {
		for i, item := range record.Access {
			if item.ID == id && item.Kind == kind && item.Expires.After(time.Now()) &&
				subtle.ConstantTimeCompare([]byte(digest), []byte(item.SecretHash)) == 1 {
				return pid, i, true
			}
		}
	}
	return "", 0, false
}

func accessView(item grant, data snapshot) grantView {
	view := grantView{ID: item.ID, Kind: item.Kind, Permission: item.Permission, Label: item.Label, Expires: item.Expires, Status: "active"}
	switch {
	case item.Member != "":
		view.Label = data.Accounts[item.Member].Email
	case !item.Expires.After(time.Now()):
		view.Status = "expired"
	case item.Kind == "human":
		view.Status = "pending"
	}
	return view
}

func (a *app) listAccess(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var err error
	result := []grantView{}
	a.store.view(scope{project: r.PathValue("id"), members: true}, func(data snapshot) {
		record := data.Projects[r.PathValue("id")]
		if record.Owner != owner {
			err = notFound
			return
		}
		for _, item := range record.Access {
			result = append(result, accessView(item, data))
		}
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, result)
}

func (a *app) createAccess(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var input struct {
		Kind       string
		Label      string
		Permission string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Label = strings.TrimSpace(input.Label)
	if (input.Kind != "agent" && input.Kind != "human") || (input.Permission != "view" && input.Permission != "edit") ||
		!validText(input.Label, 64) {
		fail(w, apiError{http.StatusBadRequest, "Enter a name and choose view or edit access."})
		return
	}
	expires := 30 * 24 * time.Hour
	if input.Kind == "human" {
		expires = 7 * 24 * time.Hour
	}
	secret := token()
	item := grant{
		ID: token(), Kind: input.Kind, Permission: input.Permission, Label: input.Label,
		SecretHash: grantDigest(secret), Expires: time.Now().Add(expires),
	}
	pid := r.PathValue("id")
	var result grantView
	err := a.store.change(metadata(pid), func(data *snapshot) error {
		record := data.Projects[pid]
		if record.Owner != owner {
			return notFound
		}
		if len(record.Access) >= 40 {
			return apiError{http.StatusConflict, "Revoke an existing entry before adding more access."}
		}
		record.Access = append(slices.Clone(record.Access), item)
		data.Projects[pid] = record
		result = accessView(item, *data)
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusCreated, struct {
		grantView
		Secret string `json:"secret"`
	}{result, item.ID + "." + secret})
}

func (a *app) changeAccess(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var input struct{ Permission string }
	if !decode(w, r, &input) {
		return
	}
	if input.Permission != "view" && input.Permission != "edit" {
		fail(w, apiError{http.StatusBadRequest, "Select view or edit access."})
		return
	}
	pid, entry := r.PathValue("id"), r.PathValue("entry")
	err := a.store.change(metadata(pid), func(data *snapshot) error {
		record := data.Projects[pid]
		if record.Owner != owner {
			return notFound
		}
		for i, item := range record.Access {
			if item.ID == entry && (item.Member != "" || item.Expires.After(time.Now())) {
				record.Access = slices.Clone(record.Access)
				record.Access[i].Permission = input.Permission
				data.Projects[pid] = record
				return nil
			}
		}
		return notFound
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, struct{}{})
}

func (a *app) revokeAccess(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	pid, entry := r.PathValue("id"), r.PathValue("entry")
	err := a.store.change(metadata(pid), func(data *snapshot) error {
		record := data.Projects[pid]
		if record.Owner != owner {
			return notFound
		}
		for i, item := range record.Access {
			if item.ID == entry {
				record.Access = slices.Delete(slices.Clone(record.Access), i, i+1)
				data.Projects[pid] = record
				return nil
			}
		}
		return apiError{http.StatusNotFound, "Access entry not found."}
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, struct{}{})
}

func (a *app) acceptInvite(w http.ResponseWriter, r *http.Request) {
	user := a.requireOwner(w, r)
	if user == "" {
		return
	}
	var input struct{ Secret string }
	if !decode(w, r, &input) {
		return
	}
	var result string
	err := a.store.change(scope{user: user, grant: grantID(input.Secret)}, func(data *snapshot) error {
		if data.Accounts[user].Email == "" {
			return apiError{http.StatusUnauthorized, "Sign in to accept this project invitation."}
		}
		id, i, ok := lookupGrant(*data, input.Secret, "human")
		if !ok {
			return invalidInvite
		}
		record := data.Projects[id]
		if record.role(user) != "" {
			return apiError{http.StatusConflict, "This account already has project access."}
		}
		record.Access = slices.Clone(record.Access)
		record.Access[i].Member = user
		record.Access[i].SecretHash = ""
		data.Projects[id] = record
		result = id
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"id": result})
}

type projectView struct {
	Project project `json:"project"`
	Role    string  `json:"role"`
}

func (a *app) getActivity(w http.ResponseWriter, r *http.Request) {
	user := a.requireOwner(w, r)
	if user == "" {
		return
	}
	var result []change
	a.store.view(metadata(r.PathValue("id")), func(data snapshot) {
		record := data.Projects[r.PathValue("id")]
		if record.role(user) != "" {
			result = append([]change{}, record.Activity...)
		}
	})
	if result == nil {
		fail(w, notFound)
		return
	}
	jsonResponse(w, http.StatusOK, result)
}

func summarizeChange(before, after project) string {
	var changed []string
	if before.Name != after.Name {
		changed = append(changed, "Renamed project")
	}
	if before.Brief != after.Brief {
		changed = append(changed, "Updated brief")
	}
	prior := make(map[string]screen, len(before.Screens))
	for _, page := range before.Screens {
		prior[page.ID] = page
	}
	for _, next := range after.Screens {
		old, exists := prior[next.ID]
		delete(prior, next.ID)
		switch {
		case !exists:
			changed = append(changed, "Added "+next.Name)
		case !reflect.DeepEqual(old, next):
			changed = append(changed, "Edited "+next.Name)
		}
	}
	for _, previous := range before.Screens {
		if _, removed := prior[previous.ID]; removed {
			changed = append(changed, "Removed "+previous.Name)
		}
	}
	if len(changed) == 0 {
		return "Updated project"
	}
	return strings.Join(changed, " · ")
}

func (a *app) commitProject(data *snapshot, record projectRecord, p project, source, actor, summary string) (project, error) {
	if record.Data.Revision != p.Revision {
		return project{}, conflict
	}
	if p.ID != record.Data.ID || !validProjectChanges(record.Data, p) {
		return project{}, apiError{http.StatusBadRequest, "Check the screen names, dimensions, and design values."}
	}
	if err := a.syncPageSources(record.Data, p); err != nil {
		return project{}, err
	}
	if summary == "" {
		summary = summarizeChange(record.Data, p)
	}
	updated := recordChange(record, p, source, actor, summary)
	data.Projects[p.ID] = updated
	return updated.Data, nil
}

func recordChange(record projectRecord, p project, source, actor, summary string) projectRecord {
	p.Revision++
	p.Updated = time.Now()
	record.Data = p
	record.Activity = append([]change{{Revision: p.Revision, Source: source, Actor: actor, Summary: summary, At: p.Updated}}, record.Activity...)
	if len(record.Activity) > 50 {
		record.Activity = record.Activity[:50]
	}
	return record
}

func requestKey(r *http.Request) string {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return key
}

func (a *app) projectForAgent(key string) (projectView, bool) {
	var result projectView
	a.store.view(byGrant(key, true), func(data snapshot) {
		if pid, i, ok := lookupGrant(data, key, "agent"); ok {
			record := data.Projects[pid]
			result = projectView{Project: record.Data, Role: record.Access[i].Permission}
		}
	})
	return result, result.Role != ""
}

func (a *app) agentRead(w http.ResponseWriter, r *http.Request) {
	result, ok := a.projectForAgent(requestKey(r))
	if !ok {
		fail(w, invalidKey)
		return
	}
	jsonResponse(w, http.StatusOK, result)
}

func (a *app) editAsAgent(w http.ResponseWriter, r *http.Request, revision int, summary string, edit func(project) (project, error)) {
	var result project
	if summary != "" && !validText(summary, 180) {
		fail(w, apiError{http.StatusBadRequest, "Use a change summary of up to 180 characters."})
		return
	}
	key := requestKey(r)
	view, ok := a.projectForAgent(key)
	if !ok {
		fail(w, invalidKey)
		return
	}
	if view.Role != "edit" {
		fail(w, denied)
		return
	}
	if view.Project.Revision != revision {
		fail(w, conflict)
		return
	}
	candidate, err := edit(view.Project)
	if err == nil {
		err = preserveAgentProject(view.Project, candidate)
	}
	if err != nil {
		fail(w, err)
		return
	}
	id, _, _ := strings.Cut(key, ".")
	review := a.reviewer("agent-" + id)
	if err := review.check(r.Context(), summary); err != nil {
		fail(w, err)
		return
	}
	if err := review.project(r.Context(), candidate); err != nil {
		fail(w, err)
		return
	}
	// Moderation can involve a network request. Check access and revision
	// again inside the transaction before committing the approved content.
	err = a.store.change(byGrant(key, true), func(data *snapshot) error {
		pid, i, ok := lookupGrant(*data, key, "agent")
		if !ok || pid != view.Project.ID {
			return invalidKey
		}
		record := data.Projects[pid]
		item := record.Access[i]
		if item.Permission != "edit" {
			return denied
		}
		if record.Data.Revision != revision || candidate.Revision != revision {
			return conflict
		}
		var commitErr error
		result, commitErr = a.commitProject(data, record, candidate, "agent", item.Label, summary)
		return commitErr
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, result)
}

func preserveAgentProject(before, after project) error {
	pages := make(map[string]screen, len(after.Screens))
	for _, page := range after.Screens {
		pages[page.ID] = page
	}
	for _, old := range before.Screens {
		page, ok := pages[old.ID]
		if !ok {
			return apiError{http.StatusForbidden, "Only people with edit access can remove pages."}
		}
		if old.Design.SourceHTML != "" && old.Design.SourceHTML != page.Design.SourceHTML {
			if page.Design.SourceHTML == "" {
				return apiError{http.StatusForbidden, "Only people with edit access can remove page source."}
			}
			current := pageLandmarks(page.Design.SourceHTML)
			for id, count := range pageLandmarks(old.Design.SourceHTML) {
				if current[id] < count {
					return apiError{http.StatusForbidden, "Only people with edit access can remove existing page sections."}
				}
			}
		}
		currentSections := editableSections(page.Design)
		for _, id := range editableSections(old.Design) {
			if !slices.Contains(currentSections, id) {
				return apiError{http.StatusForbidden, "Only people with edit access can remove sections."}
			}
		}
		if old.Link != "" && page.Link == "" {
			return apiError{http.StatusForbidden, "Only people with edit access can remove page links."}
		}
	}
	return nil
}

func editableSections(d design) []string {
	if d.Order != nil {
		return d.Order
	}
	switch d.Layout {
	case "blank":
		return nil
	case "form", "component":
		return []string{"intro"}
	default:
		return []string{"intro", "content"}
	}
}

func (a *app) agentWrite(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Project project
		Summary string
	}
	if decodeJSON(w, r.Body, &input) {
		a.editAsAgent(w, r, input.Project.Revision, input.Summary, func(project) (project, error) {
			return input.Project, nil
		})
	}
}

func (a *app) agentPatch(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int
		Summary  string
		Screen   json.RawMessage
	}
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	id := r.PathValue("screen")
	a.editAsAgent(w, r, input.Revision, input.Summary, func(p project) (project, error) {
		index := slices.IndexFunc(p.Screens, func(item screen) bool { return id == item.ID })
		if index < 0 {
			return project{}, apiError{http.StatusNotFound, "Screen not found."}
		}
		original := p.Screens[index]
		target := original
		target.Design.Items = slices.Clone(original.Design.Items)
		target.Design.Order = slices.Clone(original.Design.Order)
		target.Design.Blocks = nil
		if original.Design.Blocks != nil {
			target.Design.Blocks = slices.Clone(original.Design.Blocks)
			for i := range target.Design.Blocks {
				target.Design.Blocks[i].Items = slices.Clone(original.Design.Blocks[i].Items)
			}
		}
		decoder := json.NewDecoder(bytes.NewReader(input.Screen))
		decoder.DisallowUnknownFields()
		if len(input.Screen) == 0 || input.Screen[0] != '{' || decoder.Decode(&target) != nil || target.ID != id {
			return project{}, apiError{http.StatusBadRequest, "Provide a screen object and keep its ID."}
		}
		p.Screens = slices.Clone(p.Screens)
		p.Screens[index] = target
		return p, nil
	})
}
