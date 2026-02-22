package session

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
	"tibia-web/internal/utils"
)

type Session struct {
	ID        []byte
	IPAddress string
	Expires   time.Time
	AccountID int
}

type Manager struct {
	mu       sync.Mutex
	sessions []Session
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) Lookup(sessionID []byte, ipAddress string) int {
	if sessionID == nil || ipAddress == "" {
		return 0
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := 0; i < len(m.sessions); i++ {
		s := &m.sessions[i]

		if time.Until(s.Expires) <= 0 {
			m.sessions = utils.SwapAndPop(m.sessions, i)
			i--
			continue
		}

		if bytes.Equal(s.ID, sessionID) && s.IPAddress == ipAddress {
			return s.AccountID
		}
	}
	return 0
}

func (m *Manager) Start(w http.ResponseWriter, accountID int, ipAddress string) []byte {
	if accountID <= 0 {
		return nil
	}

	sessionID := make([]byte, 32)
	if _, err := rand.Read(sessionID); err != nil {
		return nil
	}

	expires := time.Now().Add(time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     "GOSESSID",
		Value:    hex.EncodeToString(sessionID),
		Path:     "/",
		Expires:  expires,
		Secure:   false, // Set to true if HTTPS
		HttpOnly: true,
	})

	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = append(m.sessions, Session{
		ID:        sessionID,
		IPAddress: ipAddress,
		Expires:   expires,
		AccountID: accountID,
	})

	return sessionID
}

func (m *Manager) End(w http.ResponseWriter, sessionID []byte, ipAddress string) {
	if sessionID == nil {
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:    "GOSESSID",
		Value:   "",
		Path:    "/",
		Expires: time.Unix(0, 0),
	})

	m.mu.Lock()
	defer m.mu.Unlock()
	for i := 0; i < len(m.sessions); i++ {
		s := &m.sessions[i]
		if bytes.Equal(s.ID, sessionID) && s.IPAddress == ipAddress {
			m.sessions = utils.SwapAndPop(m.sessions, i)
			break
		}
	}
}

func GetRequestSessionID(r *http.Request) []byte {
	cookie, err := r.Cookie("GOSESSID")
	if err != nil {
		return nil
	}

	sessionID, err := hex.DecodeString(cookie.Value)
	if err != nil || len(sessionID) != 32 {
		return nil
	}

	return sessionID
}
