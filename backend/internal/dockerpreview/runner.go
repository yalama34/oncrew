package dockerpreview

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/yalama34/orchestrator/internal/preview"
)

type Runner struct {
	ctx       context.Context
	docker    dockerRuntime
	appOrigin string
	mu        sync.Mutex
	last      *session
	active    bool
	work      sync.WaitGroup
}

func NewRunner(ctx context.Context, image, volume, appOrigin string) (*Runner, error) {
	origin, err := preview.ParseOrigin(appOrigin)
	if err != nil || origin.Hostname() != "localhost" && origin.Hostname() != "127.0.0.1" {
		return nil, fmt.Errorf("ONCREW_ORIGIN must be a local HTTP origin")
	}
	if image == "" || volume == "" {
		return nil, fmt.Errorf("runner image and bridge volume are required")
	}
	r := &Runner{
		ctx:       ctx,
		docker:    dockerRuntime{runnerImage: image, bridgeVolume: volume, socketDir: "/sockets"},
		appOrigin: origin.String(),
	}
	prepare, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := r.docker.prepare(prepare); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Runner) Wait() {
	r.mu.Lock()
	r.mu.Unlock()
	r.work.Wait()
}

func (r *Runner) ControlHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /runs/{run}/sessions", r.create)
	mux.HandleFunc("GET /runs/{run}/sessions/{id}", r.get)
	mux.HandleFunc("DELETE /runs/{run}/sessions/{id}", r.stop)
	return mux
}

func (r *Runner) create(w http.ResponseWriter, req *http.Request) {
	runID, err := uuid.Parse(req.PathValue("run"))
	port, portErr := strconv.Atoi(req.URL.Query().Get("port"))
	if err != nil || portErr != nil || port < 0 || port > 65535 {
		http.Error(w, "некорректный запуск или порт", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, maxArchive))
	if err != nil {
		http.Error(w, "не удалось прочитать архив запуска", http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx.Err() != nil {
		http.Error(w, "Docker Runner останавливается", http.StatusServiceUnavailable)
		return
	}
	if r.active {
		http.Error(w, ErrCapacity.Error(), http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithCancel(r.ctx)
	s := &session{Session: Session{ID: uuid.New(), Status: "building"}, runID: runID, cancel: cancel}
	r.last, r.active = s, true
	r.work.Add(1)
	go r.run(ctx, s, body, port)
	writeSession(w, http.StatusAccepted, s.Session)
}

func (r *Runner) get(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.matches(req) {
		http.NotFound(w, req)
		return
	}
	value := r.last.Session
	value.Log = r.last.log.String()
	writeSession(w, http.StatusOK, value)
}

func (r *Runner) stop(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.matches(req) && r.active {
		r.last.Status = "stopping"
		r.last.URL = ""
		r.last.cancel()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *Runner) matches(req *http.Request) bool {
	return r.last != nil && req.PathValue("id") == r.last.ID.String() && req.PathValue("run") == r.last.runID.String()
}

func writeSession(w http.ResponseWriter, status int, value Session) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (r *Runner) run(ctx context.Context, s *session, body []byte, port int) {
	defer r.work.Done()
	defer s.cancel()
	image := "oncrew-app-preview:" + s.ID.String()
	status, message := "failed", "Сборка Docker завершилась ошибкой"
	defer func() {
		r.mu.Lock()
		s.URL = ""
		r.mu.Unlock()
		r.docker.cleanup(s, image)
		r.mu.Lock()
		defer r.mu.Unlock()
		if ctx.Err() != nil {
			status, message = "stopped", ""
		}
		s.Status, s.Error, r.active = status, message, false
	}()

	buildCtx, cancel := context.WithTimeout(ctx, buildTimeout)
	err := r.docker.build(buildCtx, body, image, &s.log)
	if err != nil {
		if buildCtx.Err() == context.DeadlineExceeded {
			message = "Сборка не завершилась за 5 минут"
		}
		_, _ = fmt.Fprintln(&s.log, err)
		cancel()
		return
	}
	cancel()
	r.mu.Lock()
	if ctx.Err() == nil {
		s.Status = "starting"
	}
	r.mu.Unlock()

	startCtx, cancel := context.WithTimeout(ctx, startTimeout)
	err = r.docker.start(startCtx, s, image, port)
	socket := r.docker.socket(s.ID.String())
	origin := "http://" + s.ID.String() + ".localhost:8083"
	if err == nil {
		err = awaitHTTP(startCtx, socket, origin)
	}
	cancel()
	app, _ := resourceNames(s.ID.String())
	if err != nil {
		message = "Приложение не ответило по HTTP. Проверьте порт и команду запуска"
		_, _ = fmt.Fprintln(&s.log, err)
		logCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		_ = runLogged(logCtx, &s.log, "logs", "--tail", "40", app)
		return
	}
	expires := time.Now().Add(sessionTTL)
	r.mu.Lock()
	if ctx.Err() == nil {
		s.Status, s.URL, s.ExpiresAt = "running", origin+"/", expires
		s.proxy = appProxy(socket, origin, r.appOrigin)
	}
	r.mu.Unlock()

	lifetime, cancel := context.WithDeadline(ctx, expires)
	defer cancel()
	err = runLogged(lifetime, &s.log, "wait", app)
	switch lifetime.Err() {
	case context.DeadlineExceeded:
		status, message = "expired", "Время Docker-превью истекло"
	case nil:
		message = "Приложение завершило работу"
		if err != nil {
			log.Printf("[DOCKER PREVIEW] wait: %v", err)
		}
	}
}

func awaitHTTP(ctx context.Context, socket, origin string) error {
	client := &http.Client{
		Transport: socketTransport(socket), Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (r *Runner) PublicHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		appHeaders(w.Header(), r.appOrigin)
		if req.Method == http.MethodConnect || req.Method == http.MethodTrace || req.Header.Get("Upgrade") != "" {
			http.Error(w, "неподдерживаемый HTTP-запрос", http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		s := r.last
		var handler http.Handler
		if s != nil && s.Status == "running" && time.Now().Before(s.ExpiresAt) &&
			strings.EqualFold(req.Host, s.ID.String()+".localhost:8083") {
			handler = s.proxy
		}
		r.mu.Unlock()
		if handler == nil {
			http.NotFound(w, req)
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, 4<<20)
		handler.ServeHTTP(w, req)
	})
}
