package backend

import (
	"net/http"
	"strconv"
	"time"
)

// Limit active designs independently of request length or page count.
// Waiting requests have no provider calls, files or database tx in flight.
func (a *app) acquireDesign(r *http.Request, g *generator, stream generationResponse, user, projectID string) bool {
	a.workersOnce.Do(func() {
		n, err := strconv.Atoi(appSetting("GENERATION_WORKERS"))
		if err != nil || n <= 0 {
			n = 4
		}
		a.workers = make(chan struct{}, n)
	})
	if r.Context().Err() != nil {
		return false
	}
	select {
	case a.workers <- struct{}{}:
		return true
	default:
	}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		g.report("queue", "Waiting for a design slot", "Other designs are running. Your brief will start automatically.")
		select {
		case <-r.Context().Done():
			return false
		case <-ticker.C:
			continue
		case a.workers <- struct{}{}:
		}
		break
	}
	// The user may have disconnected, signed out or lost edit access while waiting.
	current, sid := a.owner(r)
	data, err := a.store.fetch(metadata(projectID))
	role := data.Projects[projectID].role(user)
	if err != nil || current != user || (role != "owner" && role != "edit") || r.Context().Err() != nil {
		a.releaseDesign()
		stream.fail(denied)
		return false
	}
	service, status := a.designService(sid)
	if status.Reconnect || service.enabled() != g.enabled() || service.model != g.model || service.openRouter != g.openRouter || service.provider != g.provider || service.imageOptions != g.imageOptions {
		a.releaseDesign()
		stream.fail(apiError{http.StatusConflict, "Model settings changed while waiting. Check Settings and try again."})
		return false
	}
	service.progress = g.progress
	*g = service
	return true
}

func (a *app) releaseDesign() { <-a.workers }
