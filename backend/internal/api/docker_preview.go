package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/yalama34/orchestrator/internal/dockerpreview"
	"github.com/yalama34/orchestrator/internal/store"
)

func (h *ArtifactHandler) DockerPreview(w http.ResponseWriter, r *http.Request) {
	if h.Docker == nil {
		http.Error(w, "Docker-превью отключено", http.StatusServiceUnavailable)
		return
	}
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "некорректный запуск", http.StatusBadRequest)
		return
	}
	var id uuid.UUID
	var bundle []byte
	var options struct {
		Port int `json:"port"`
	}
	if r.Method == http.MethodPost {
		if r.ContentLength != 0 {
			err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&options)
		}
		if err != nil || options.Port < 0 || options.Port > 65535 {
			http.Error(w, "некорректный порт", http.StatusBadRequest)
			return
		}
		artifacts, err := h.Store.ListPreviewArtifacts(r.Context(), runID)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrNotFound):
				http.Error(w, "запуск не найден", http.StatusNotFound)
			case errors.Is(err, store.ErrRunNotFinished):
				http.Error(w, "дождитесь завершения запуска", http.StatusConflict)
			default:
				http.Error(w, "не удалось загрузить файлы запуска", http.StatusInternalServerError)
			}
			return
		}
		bundle, err = dockerpreview.BuildContext(artifacts)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
	} else {
		id, err = uuid.Parse(chi.URLParam(r, "previewID"))
		if err != nil {
			http.Error(w, "некорректная сессия", http.StatusBadRequest)
			return
		}
	}
	status, body, err := h.Docker.Request(r.Context(), r.Method, runID, id, options.Port, bundle)
	if err != nil {
		http.Error(w, "Docker Runner недоступен. Проверьте, что запущен профиль docker-preview", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusOK || status == http.StatusAccepted {
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
