package dockerpreview

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	buildTimeout = 5 * time.Minute
	startTimeout = 30 * time.Second
	sessionTTL   = 15 * time.Minute
	maxArchive   = MaxContextBytes + 2<<20
	maxBuildLog  = 32 << 10
)

var ErrCapacity = errors.New("уже работает одно Docker-превью")

type Session struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	Log       string    `json:"log"`
	Error     string    `json:"error,omitempty"`
	URL       string    `json:"url,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

type session struct {
	Session
	runID  uuid.UUID
	cancel context.CancelFunc
	log    logTail
	proxy  http.Handler
}

type logTail struct {
	mu sync.Mutex
	b  []byte
}

func (l *logTail) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(p) >= maxBuildLog {
		l.b = append(l.b[:0], p[len(p)-maxBuildLog:]...)
	} else {
		if drop := len(l.b) + len(p) - maxBuildLog; drop > 0 {
			l.b = l.b[:copy(l.b, l.b[drop:])]
		}
		l.b = append(l.b, p...)
	}
	return len(p), nil
}

func (l *logTail) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(bytes.ToValidUTF8(l.b, []byte("�")))
}
