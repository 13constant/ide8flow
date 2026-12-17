package backend

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"time"
)

type savedRouterConnection struct {
	imageOptions
	Model  string `json:"model"`
	Secret []byte `json:"secret"`
}

// Store the encryption key separately from the workspace snapshot.
func (s *store) routerCipher(create bool) (cipher.AEAD, error) {
	path := s.path + ".openrouter.key"
	key, err := os.ReadFile(path)
	if create && errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		_, writeErr := file.Write(key)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		if err := errors.Join(writeErr, file.Close()); err != nil {
			_ = os.Remove(path)
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *store) routerConnection(sid string) routerConnection {
	var saved *savedRouterConnection
	s.view(scope{session: sid}, func(data snapshot) {
		entry := data.Sessions[sid]
		if entry.Expires.After(time.Now()) {
			saved = entry.OpenRouter
		}
	})
	return s.decryptRouterConnection(sid, saved)
}

func (s *store) decryptRouterConnection(sid string, saved *savedRouterConnection) routerConnection {
	if saved == nil {
		return routerConnection{}
	}
	conn := routerConnection{model: saved.Model, imageOptions: saved.imageOptions}
	encryption, err := s.routerCipher(false)
	if err != nil || len(saved.Secret) < encryption.NonceSize() {
		return conn
	}
	nonce, encrypted := saved.Secret[:encryption.NonceSize()], saved.Secret[encryption.NonceSize():]
	key, err := encryption.Open(nil, nonce, encrypted, []byte(sid))
	if err == nil {
		conn.key = string(key)
	}
	return conn
}

func (s *store) configureRouter(sid string, input *routerConfiguration) (routerConnection, error) {
	var conn routerConnection
	err := s.change(scope{session: sid}, func(data *snapshot) error {
		entry, ok := data.Sessions[sid]
		if !ok {
			return apiError{http.StatusUnauthorized, "Your Studio session expired. Reload Studio to reconnect."}
		}
		if input != nil {
			var err error
			conn, err = input.connection(s.decryptRouterConnection(sid, entry.OpenRouter))
			if err != nil {
				return err
			}
			encryption, err := s.routerCipher(true)
			if err != nil {
				return err
			}
			nonce := make([]byte, encryption.NonceSize())
			if _, err := rand.Read(nonce); err != nil {
				return err
			}
			entry.OpenRouter = &savedRouterConnection{Model: conn.model, imageOptions: conn.imageOptions, Secret: encryption.Seal(nonce, nonce, []byte(conn.key), []byte(sid))}
		} else {
			entry.OpenRouter = nil
		}
		data.Sessions[sid] = entry
		return nil
	})
	return conn, err
}
