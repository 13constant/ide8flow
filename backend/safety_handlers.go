package backend

import (
	"errors"
	"net/http"
)

func (p *safetyPolicy) version() string {
	v := "1"
	if p.strict {
		v += "-strict"
	}
	if p.key != "" {
		v += "-moderated"
	}
	return v
}

func (a *app) safetyStatus(w http.ResponseWriter, r *http.Request) {
	if a.requireOwner(w, r) == "" {
		return
	}
	jsonResponse(w, 200, map[string]bool{"moderated": a.safety.key != "", "strict": a.safety.strict})
}

func (s generationResponse) policyError(err error) bool {
	var problem apiError
	if errors.As(err, &problem) {
		s.fail(problem)
		return true
	}
	return false
}
