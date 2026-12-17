package backend

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

type account struct {
	Email string `json:"email,omitempty"`
	Salt  string `json:"salt,omitempty"`
	Hash  string `json:"hash,omitempty"`
}

type session struct {
	Owner      string                 `json:"owner"`
	Expires    time.Time              `json:"expires"`
	OpenRouter *savedRouterConnection `json:"openRouter,omitempty"`
	DirectAI   *savedRouterConnection `json:"directAI,omitempty"`
}

type projectRecord struct {
	Count       int                `json:"-"`
	Notes       *projectNotes      `json:"notes,omitempty"`
	SharePolicy string             `json:"sharePolicy,omitempty"`
	Owner       string             `json:"owner"`
	Share       string             `json:"share,omitempty"`
	Data        project            `json:"data"`
	Access      []grant            `json:"access,omitempty"`
	Activity    []change           `json:"activity,omitempty"`
	Generation  *projectGeneration `json:"generation,omitempty"`
}

type snapshot struct {
	Accounts map[string]account       `json:"accounts"`
	Sessions map[string]session       `json:"sessions"`
	Projects map[string]projectRecord `json:"projects"`
}

func token() string {
	var bytes [24]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes[:])
}
