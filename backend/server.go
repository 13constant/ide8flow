package backend

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	frontend "ide8flow/web"

	"golang.org/x/crypto/pbkdf2"
)

const sessionCookie = "spindle_session"
const sessionAge = 30 * 24 * time.Hour

type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }

var (
	notFound = apiError{http.StatusNotFound, "Project not found."}
	conflict = apiError{http.StatusConflict, "This project has a newer revision."}
)

type app struct {
	safety          *safetyPolicy
	store           *store
	generator       generator
	router          *openRouter
	directTransport http.RoundTripper
	secure          bool
	mu              sync.Mutex
	attempts        map[string]attempt
	runningFlows    map[string]bool
	workersOnce     sync.Once
	workers         chan struct{}
}

type attempt struct {
	count int
	until time.Time
}

type workspace struct {
	Email    string            `json:"email"`
	AI       bool              `json:"ai"`
	AIStatus aiStatus          `json:"aiStatus"`
	Projects []project         `json:"projects"`
	Roles    map[string]string `json:"roles"`
	Counts   map[string]int    `json:"counts,omitempty"`
}

// Honor existing installations while letting the new settings take precedence,
// even when the operator deliberately clears a setting.
func appSetting(key string) string {
	if value, ok := os.LookupEnv("IDE8FLOW_" + key); ok {
		return value
	}
	return os.Getenv("SPINDLE_" + key)
}

// Run serves Studio or runs the requested offline export.
func Run() {
	path := appSetting("DATA")
	if path == "" {
		path = "data/workspace.json"
	}
	backend, err := newStore(path)
	if err != nil {
		log.Fatal(err)
	}
	defer backend.Close()
	if len(os.Args) == 3 && os.Args[1] == "--export-workspace" {
		if err := backend.exportSnapshot(os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	service, err := newGenerator()
	if err != nil {
		log.Fatal(err)
	}
	application := &app{
		store: backend, generator: service,
		router: newOpenRouter(openRouterURL, providerHTTP(nil)),
		secure: appSetting("SECURE_COOKIES") == "1", attempts: make(map[string]attempt),
	}
	application.refreshProjectKits()
	addr := appSetting("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{
		Addr: addr, Handler: application.routes(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second,
		WriteTimeout: 95 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("ide8flow listening on http://%s", addr)
	log.Fatal(server.ListenAndServe())
}

func (a *app) routes() http.Handler {
	if a.safety == nil {
		a.safety = newSafetyPolicy()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/projects/{id}/notes", a.getNotes)
	mux.HandleFunc("GET /api/agent/notes", a.getAgentNotes)
	mux.HandleFunc("GET /api/safety", a.safetyStatus)
	mux.HandleFunc("GET /api/workspace", a.getWorkspace)
	mux.HandleFunc("POST /api/auth/{action}", a.auth)
	mux.HandleFunc("POST /api/projects", a.createProject)
	mux.HandleFunc("GET /api/projects", a.listProjects)
	mux.HandleFunc("GET /api/projects/{id}", a.getProject)
	mux.HandleFunc("GET /api/projects/{id}/events", a.projectEvents)
	mux.HandleFunc("PUT /api/projects/{id}", a.saveProject)
	mux.HandleFunc("PATCH /api/projects/{id}", a.patchProject)
	mux.HandleFunc("GET /api/projects/{id}/activity", a.getActivity)
	mux.HandleFunc("GET /api/projects/{id}/access", a.listAccess)
	mux.HandleFunc("POST /api/projects/{id}/access", a.createAccess)
	mux.HandleFunc("PATCH /api/projects/{id}/access/{entry}", a.changeAccess)
	mux.HandleFunc("DELETE /api/projects/{id}/access/{entry}", a.revokeAccess)
	mux.HandleFunc("POST /api/invitations/accept", a.acceptInvite)
	mux.HandleFunc("GET /api/agent/project", a.agentRead)
	mux.HandleFunc("GET /api/agent/AGENTS.md", a.agentInstructions)
	mux.HandleFunc("GET /api/agent/skills/{name}/SKILL.md", a.agentSkill)
	mux.HandleFunc("PUT /api/agent/project", a.agentWrite)
	mux.HandleFunc("PATCH /api/agent/screens/{screen}", a.agentPatch)
	mux.HandleFunc("POST /api/projects/{id}/share", a.share)
	mux.HandleFunc("POST /api/projects/{id}/export", a.exportFrontend)
	mux.HandleFunc("GET /api/projects/{id}/agent-kit", a.downloadAgentKit)
	mux.HandleFunc("GET /api/projects/{id}/generation", a.pendingGeneration)
	mux.HandleFunc("POST /api/projects/{id}/website-layout", a.syncWebsiteLayout)
	mux.HandleFunc("POST /api/generate", a.generate)
	mux.HandleFunc("POST /api/generate/flow", a.generateFlow)
	mux.HandleFunc("GET /api/ai/openrouter", a.configureOpenRouter)
	mux.HandleFunc("PUT /api/ai/openrouter", a.configureOpenRouter)
	mux.HandleFunc("DELETE /api/ai/openrouter", a.configureOpenRouter)
	mux.HandleFunc("GET /api/ai/openrouter/models", a.listOpenRouterModels)
	mux.HandleFunc("POST /api/ai/openrouter/test", a.testOpenRouter)
	mux.HandleFunc("GET /api/ai/providers", a.listProviders)
	mux.HandleFunc("GET /api/ai/{provider}", a.directProviderAPI)
	mux.HandleFunc("PUT /api/ai/{provider}", a.directProviderAPI)
	mux.HandleFunc("DELETE /api/ai/{provider}", a.directProviderAPI)
	mux.HandleFunc("GET /api/ai/{provider}/models", a.directProviderAPI)
	mux.HandleFunc("POST /api/ai/{provider}/models", a.directProviderAPI)
	mux.HandleFunc("POST /api/ai/{provider}/test", a.directProviderAPI)
	mux.HandleFunc("POST /api/validate-module", a.validateModule)
	mux.HandleFunc("POST /api/validate-page", a.validatePage)
	mux.HandleFunc("GET /api/share/{token}", a.getShared)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, apiError{http.StatusNotFound, "API route not found."})
	})
	web := frontend.Files
	mux.Handle("GET /assets/", serveAssets(web))
	mux.HandleFunc("GET /p/{token}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web, "shared.html")
	})
	mux.HandleFunc("GET /studio", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web, "index.html")
	})
	mux.HandleFunc("GET /terms", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web, "terms.html")
	})
	mux.HandleFunc("GET /privacy", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web, "privacy.html")
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web, "home.html")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/p/") || strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/studio" {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https:; img-src 'self' data: https:; font-src 'self' data: https:; media-src 'self' data: https:; frame-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(w, apiError{http.StatusForbidden, "Open the workspace to continue."})
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
				origin := r.Header.Get("Origin")
				parsed, _ := url.Parse(origin)
				if media != "application/json" || (origin != "" && (parsed == nil || !strings.EqualFold(parsed.Host, r.Host) ||
					(parsed.Scheme != "https" && (a.secure || r.TLS != nil || parsed.Scheme != "http")))) {
					fail(w, apiError{http.StatusForbidden, "Request must come from this workspace."})
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func jsonResponse(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func fail(w http.ResponseWriter, err error) {
	var expected apiError
	if errors.As(err, &expected) {
		jsonResponse(w, expected.status, map[string]string{"error": expected.message})
		return
	}
	log.Print(err)
	jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "The workspace could not complete the request."})
}

func decode(w http.ResponseWriter, r *http.Request, body any) bool {
	return decodeJSON(w, http.MaxBytesReader(w, r.Body, 512<<10), body)
}

func decodeJSON(w http.ResponseWriter, source io.Reader, body any) bool {
	decoder := json.NewDecoder(source)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(body); err != nil || decoder.Decode(new(any)) != io.EOF {
		fail(w, apiError{http.StatusBadRequest, "Invalid request."})
		return false
	}
	return true
}

func (a *app) owner(r *http.Request) (string, string) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", ""
	}
	var owner string
	a.store.view(scope{session: cookie.Value}, func(data snapshot) {
		entry, ok := data.Sessions[cookie.Value]
		if ok && entry.Expires.After(time.Now()) {
			owner = entry.Owner
		}
	})
	return owner, cookie.Value
}

func (a *app) requireOwner(w http.ResponseWriter, r *http.Request) string {
	owner, _ := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Open the workspace again to continue."})
	}
	return owner
}

func (a *app) setSession(w http.ResponseWriter, id string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: id, Path: "/", HttpOnly: true,
		Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: age,
	})
}

func (a *app) workspaceFor(owner, sid string, compact bool) workspace {
	g, status := a.designService(sid)
	response := workspace{AI: g.enabled(), AIStatus: status, Projects: []project{}, Roles: make(map[string]string), Counts: make(map[string]int)}
	a.store.view(scope{user: owner, member: owner, pages: !compact, catalog: compact}, func(data snapshot) {
		response.Email = data.Accounts[owner].Email
		for _, record := range data.Projects {
			if role := record.role(owner); role != "" {
				response.Projects = append(response.Projects, record.Data)
				response.Roles[record.Data.ID] = role
				response.Counts[record.Data.ID] = record.Count
			}
		}
	})
	sort.Slice(response.Projects, func(i, j int) bool {
		return response.Projects[i].Updated.After(response.Projects[j].Updated)
	})
	return response
}

// The homepage only needs navigation metadata. Do not create a guest session
// or transfer page HTML, briefs and model configuration to show recent work.
func (a *app) listProjects(w http.ResponseWriter, r *http.Request) {
	type summary struct {
		ID      string    `json:"id"`
		Name    string    `json:"name"`
		Screens int       `json:"screens"`
		Updated time.Time `json:"updated"`
	}
	items := []summary{}
	if owner, _ := a.owner(r); owner != "" {
		a.store.view(scope{member: owner, catalog: true}, func(data snapshot) {
			for _, record := range data.Projects {
				if record.role(owner) != "" {
					p := record.Data
					items = append(items, summary{p.ID, p.Name, record.Count, p.Updated})
				}
			}
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Updated.After(items[j].Updated) })
	jsonResponse(w, http.StatusOK, items)
}

func (a *app) getWorkspace(w http.ResponseWriter, r *http.Request) {
	owner, sid := a.owner(r)
	if owner == "" {
		if !a.allowed(r, "guest", 20) {
			fail(w, apiError{http.StatusTooManyRequests, "Too many new sessions. Try again in a minute."})
			return
		}
		owner, sid := token(), token()
		err := a.store.change(scope{}, func(data *snapshot) error {
			data.Accounts[owner] = account{}
			data.Sessions[sid] = session{Owner: owner, Expires: time.Now().Add(sessionAge)}
			return nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		a.setSession(w, sid, int(sessionAge.Seconds()))
		jsonResponse(w, http.StatusOK, a.workspaceFor(owner, sid, r.URL.Query().Get("summary") == "1"))
		return
	}
	jsonResponse(w, http.StatusOK, a.workspaceFor(owner, sid, r.URL.Query().Get("summary") == "1"))
}

func (a *app) allowed(r *http.Request, group string, limit int) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := group + ":" + host
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, item := range a.attempts {
		if now.After(item.until) {
			delete(a.attempts, id)
		}
	}
	entry := a.attempts[key]
	if a.attempts == nil {
		a.attempts = make(map[string]attempt)
	}
	if entry.count >= limit {
		return false
	}
	if entry.count == 0 {
		entry.until = now.Add(time.Minute)
	}
	entry.count++
	a.attempts[key] = entry
	return true
}

func passwordHash(password, salt string) string {
	return hex.EncodeToString(pbkdf2.Key([]byte(password), []byte(salt), 600000, 32, sha256.New))
}

func (a *app) auth(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	owner, oldSession := a.owner(r)
	if action == "logout" {
		if oldSession != "" {
			if err := a.store.change(scope{session: oldSession}, func(data *snapshot) error {
				delete(data.Sessions, oldSession)
				return nil
			}); err != nil {
				fail(w, err)
				return
			}
		}
		a.setSession(w, "", -1)
		jsonResponse(w, http.StatusOK, struct{}{})
		return
	}
	if action != "signup" && action != "login" {
		fail(w, apiError{http.StatusNotFound, "Unknown account action."})
		return
	}
	if !a.allowed(r, "auth", 12) {
		fail(w, apiError{http.StatusTooManyRequests, "Too many attempts. Try again in a minute."})
		return
	}
	var input struct{ Email, Password string }
	if !decode(w, r, &input) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || len(input.Password) < 8 || len(input.Password) > 128 {
		fail(w, apiError{http.StatusBadRequest, "Enter a valid email and a password between 8 and 128 characters."})
		return
	}
	sid := token()
	if action == "login" {
		found := account{Salt: "spindle", Hash: strings.Repeat("0", 64)}
		var id string
		a.store.view(scope{email: email}, func(data snapshot) {
			for key, entry := range data.Accounts {
				if entry.Email == email {
					found, id = entry, key
					break
				}
			}
		})
		if subtle.ConstantTimeCompare([]byte(passwordHash(input.Password, found.Salt)), []byte(found.Hash)) != 1 || id == "" {
			fail(w, apiError{http.StatusUnauthorized, "The email or password is incorrect."})
			return
		}
		owner = id
	} else {
		if owner == "" {
			owner = token()
		}
	}
	var signupAccount account
	if action == "signup" {
		salt := token()
		signupAccount = account{Email: email, Salt: salt, Hash: passwordHash(input.Password, salt)}
	}
	err = a.store.change(scope{session: oldSession, email: email, user: owner}, func(data *snapshot) error {
		if action == "signup" {
			if data.Accounts[owner].Email != "" {
				return apiError{http.StatusConflict, "This workspace already has an account."}
			}
			for _, entry := range data.Accounts {
				if entry.Email == email {
					return apiError{http.StatusConflict, "An account already uses that email."}
				}
			}
			data.Accounts[owner] = signupAccount
		}
		delete(data.Sessions, oldSession)
		data.Sessions[sid] = session{Owner: owner, Expires: time.Now().Add(sessionAge)}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	a.setSession(w, sid, int(sessionAge.Seconds()))
	jsonResponse(w, http.StatusOK, a.workspaceFor(owner, sid, r.URL.Query().Get("summary") == "1"))
}

func (a *app) createProject(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var input struct {
		Name    string
		Brief   string
		Screens []screen
	}
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	if !validText(input.Name, 96) {
		fail(w, apiError{http.StatusBadRequest, "Enter a project name up to 96 characters."})
		return
	}
	p := blankProject(strings.TrimSpace(input.Name))
	if input.Screens != nil {
		p.Screens = input.Screens
	}
	p.Brief = input.Brief
	if !validProject(p) {
		fail(w, apiError{http.StatusBadRequest, "Check the project name, brief, and screens."})
		return
	}
	if err := a.reviewer(owner).project(r.Context(), p); err != nil {
		fail(w, err)
		return
	}
	if err := a.prepareProjectDirectory(p.ID); err != nil {
		fail(w, err)
		return
	}
	if err := a.syncPageSources(project{}, p); err != nil {
		fail(w, err)
		return
	}
	err := a.store.change(scope{}, func(data *snapshot) error {
		data.Projects[p.ID] = projectRecord{Owner: owner, Data: p}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusCreated, p)
}

func (a *app) saveProject(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var p project
	if !decodeJSON(w, r.Body, &p) {
		return
	}
	if p.ID != r.PathValue("id") {
		fail(w, apiError{http.StatusBadRequest, "Check the screen names, dimensions, and design values."})
		return
	}
	var role string
	a.store.view(metadata(p.ID), func(data snapshot) { role = data.Projects[p.ID].role(owner) })
	if role == "" {
		fail(w, notFound)
		return
	}
	if role == "view" {
		fail(w, denied)
		return
	}
	if err := a.reviewer(owner).project(r.Context(), p); err != nil {
		fail(w, err)
		return
	}
	err := a.store.change(scope{project: p.ID, pages: true, user: owner}, func(data *snapshot) error {
		record := data.Projects[p.ID]
		switch record.role(owner) {
		case "":
			return notFound
		case "view":
			return denied
		}
		actor := data.Accounts[owner].Email
		if actor == "" {
			actor = "Workspace owner"
		}
		var err error
		p, err = a.commitProject(data, record, p, "human", actor, "")
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, p)
}

func (a *app) share(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var input struct{ Action string }
	if !decode(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	var checked int
	if input.Action == "enable" || input.Action == "rotate" {
		var target project
		a.store.view(withPages(id), func(data snapshot) {
			if rec := data.Projects[id]; rec.Owner == owner {
				target = rec.Data
			}
		})
		if target.ID == "" {
			fail(w, notFound)
			return
		}
		if err := a.reviewer(owner).project(r.Context(), target); err != nil {
			fail(w, err)
			return
		}
		checked = target.Revision
	}
	var shareToken string
	var pendingCheck bool
	change := func(data *snapshot) error {
		record := data.Projects[id]
		if record.Owner != owner {
			return notFound
		}
		switch input.Action {
		case "enable", "rotate":
			if record.Data.Revision != checked {
				return conflict
			}
			record.SharePolicy = a.safety.version()
			if record.Count == 0 {
				return apiError{http.StatusBadRequest, "Add a screen before sharing this project."}
			}
			if record.Share == "" || input.Action == "rotate" {
				record.Share = token()
			}
		case "disable":
			record.Share = ""
		default:
			return apiError{http.StatusBadRequest, "Unknown sharing action."}
		}
		shareToken = record.Share
		data.Projects[id] = record
		return nil
	}
	var err error
	if input.Action == "status" {
		a.store.view(metadata(id), func(data snapshot) {
			record := data.Projects[id]
			if record.Owner != owner {
				err = notFound
			}
			shareToken = record.Share
			pendingCheck = shareToken != "" && record.SharePolicy != a.safety.version() && !(record.SharePolicy == "" && a.safety.key == "")
		})
	} else {
		err = a.store.change(metadata(id), change)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if pendingCheck {
		jsonResponse(w, 200, map[string]any{"needsReview": true})
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"token": shareToken})
}

func (a *app) getShared(w http.ResponseWriter, r *http.Request) {
	var legacy bool
	var response struct {
		Name     string   `json:"name"`
		Screens  []screen `json:"screens"`
		Revision int      `json:"revision"`
	}
	a.store.view(scope{share: r.PathValue("token"), pages: r.Method != "HEAD"}, func(data snapshot) {
		for _, entry := range data.Projects {
			if entry.Share == r.PathValue("token") && entry.Share != "" && (entry.SharePolicy == a.safety.version() || entry.SharePolicy == "" && a.safety.key == "") {
				legacy = entry.SharePolicy == ""
				response.Name, response.Screens = entry.Data.Name, entry.Data.Screens
				response.Revision = entry.Data.Revision
				break
			}
		}
	})
	if legacy && response.Name != "" {
		if a.safety.local(response.Name) != nil {
			response.Name = ""
		}
		for _, page := range response.Screens {
			if a.safety.local(page.Name+" "+designWords(page.Design)) != nil {
				response.Name = ""
				break
			}
		}
	}
	if response.Name == "" {
		fail(w, apiError{http.StatusNotFound, "This preview is unavailable. Its link may have been turned off."})
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("X-Project-Revision", strconv.Itoa(response.Revision))
		w.WriteHeader(http.StatusOK)
		return
	}
	jsonResponse(w, http.StatusOK, response)
}

func (a *app) generationProject(w http.ResponseWriter, owner, id string) (string, bool) {
	if id == "" {
		fail(w, apiError{http.StatusBadRequest, "Create a project before generating a design."})
		return "", false
	}
	var role, name string
	a.store.view(metadata(id), func(data snapshot) {
		record := data.Projects[id]
		role, name = record.role(owner), record.Data.Name
	})
	switch role {
	case "owner", "edit":
		return name, true
	case "view":
		fail(w, denied)
	default:
		fail(w, notFound)
	}
	return "", false
}

func (a *app) generate(w http.ResponseWriter, r *http.Request) {
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Open Studio to start a session."})
		return
	}
	var input brief
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	if strings.TrimSpace(input.Prompt) == "" || (input.Device != "desktop" && input.Device != "tablet" && input.Device != "mobile") ||
		!validSurface(input.Surface) ||
		(input.Current != nil && !validDesign(*input.Current)) {
		fail(w, apiError{http.StatusBadRequest, "Enter a design brief and choose a valid frame size."})
		return
	}
	if input.Section != "" && (input.Current == nil || !blockID.MatchString(input.Section)) {
		fail(w, apiError{http.StatusBadRequest, "Choose a section from the current screen."})
		return
	}
	name, ok := a.generationProject(w, owner, input.ProjectID)
	if !ok {
		return
	}
	if input.ReferenceID != "" && input.Current == nil && input.Selection == nil {
		if ref := a.referenceScreen(input.ProjectID, owner, input.ReferenceID); ref != nil && ref.Surface == input.Surface {
			input.reference = ref
		}
	}
	projectID := input.ProjectID
	input.skillRoot = filepath.Join(a.store.path+".projects", input.ProjectID)
	input.Name, input.ProjectID = name, ""
	g, status := a.designService(sid)
	if status.Reconnect {
		fail(w, apiError{http.StatusConflict, "Reconnect the selected AI provider to continue."})
		return
	}
	stream := startGeneration(w, r, &g, "Preparing the "+input.Device+" design for "+name+".")
	if !a.acquireDesign(r, &g, stream, owner, projectID) {
		return
	}
	defer a.releaseDesign()
	if !g.useReferences(input.Images, stream) {
		return
	}
	if !a.beginDesign(r.Context(), &g, stream, owner, projectID, input.Prompt, input.Surface, input.Device, input.Research, input.Current, input.Selection, input.Current != nil || input.Selection != nil || input.reference != nil && input.Research.Mode != "deep") {
		return
	}
	if input.Selection != nil {
		if !g.enabled() {
			stream.fail(apiError{http.StatusConflict, "Connect a model in Settings to edit a selection."})
			return
		}
		if input.Selection.HTML == "" || (input.Selection.Kind != "text" && input.Selection.Kind != "element") {
			stream.fail(apiError{http.StatusBadRequest, "Select text or a page element first."})
			return
		}
		replacement, err := g.editSelection(r.Context(), input)
		if err != nil {
			if stream.policyError(err) {
				return
			}
			message := "The model could not edit this selection. Your page is unchanged."
			var issue pageFailure
			if errors.As(err, &issue) {
				message = issue.Error()
			}
			message = g.providerFailure(err, message)
			stream.fail(apiError{http.StatusBadGateway, message})
			return
		}
		stream.result(map[string]string{"replacement": replacement})
		return
	}
	response, err := g.propose(r.Context(), input)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if g.enabled() {
			if stream.policyError(err) {
				return
			}
			log.Printf("Generation: %v", err)
			message := "The design provider could not complete this request. Try again in a moment."
			var issue pageFailure
			if errors.As(err, &issue) {
				message = issue.Error() + " Your brief is ready to retry."
			}
			message = g.providerFailure(err, message)
			stream.fail(apiError{http.StatusBadGateway, message})
		} else {
			stream.fail(apiError{http.StatusUnprocessableEntity, err.Error()})
		}
		return
	}
	if err := g.review.check(r.Context(), designWords(response)); err != nil {
		stream.policyError(err)
		return
	}
	if input.Current == nil && (input.reference == nil || g.memory.previous == "") {
		g.saveDirection("", response)
	}
	stream.result(response)
}
