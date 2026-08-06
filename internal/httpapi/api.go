package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

const (
	maxTTLSeconds = 365 * 24 * 60 * 60
	maxBodySize   = 1 << 20
)

type api struct {
	store *kv.Store
}

type getKeyResponse struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type putKeyRequest struct {
	Value      string `json:"value"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	return json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) error {
	return writeJSON(w, status, errorResponse{
		Code:    code,
		Message: message,
	})
}

func (a *api) getKey(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	value, ok := a.store.Get(key)
	if !ok {
		if err := writeError(w, http.StatusNotFound, "NOT_FOUND", "key not found"); err != nil {
			log.Printf("write error response: %v", err)
		}
		return
	}
	if err := writeJSON(w, http.StatusOK, getKeyResponse{
		Key:   key,
		Value: value,
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
}

func (a *api) putKey(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)

	var body putKeyRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			if err := writeError(w, http.StatusRequestEntityTooLarge, "LARGE_BODY", "request body too large"); err != nil {
				log.Printf("write error response: %v", err)
			}
		} else {
			if err := writeError(w, http.StatusBadRequest, "BAD_REQUEST", "incorrect body"); err != nil {
				log.Printf("write error response: %v", err)
			}
		}
		return
	}

	var check putKeyRequest
	if err := decoder.Decode(&check); !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			if err := writeError(w, http.StatusRequestEntityTooLarge, "LARGE_BODY", "request body too large"); err != nil {
				log.Printf("write error response: %v", err)
			}
		} else {
			if err := writeError(w, http.StatusBadRequest, "BAD_REQUEST", "incorrect body"); err != nil {
				log.Printf("write error response: %v", err)
			}
		}
		return
	}

	if body.TTLSeconds < 0 || body.TTLSeconds > maxTTLSeconds {
		if err := writeError(w, http.StatusUnprocessableEntity, "INVALID_TTL", "ttl_seconds should be in [0, 31536000]"); err != nil {
			log.Printf("write error response: %v", err)
		}
		return
	}

	created, err := a.store.Set(key, body.Value, time.Duration(body.TTLSeconds)*time.Second)
	if err != nil {
		if errors.Is(err, kv.ErrInvalidTTL) {
			if err := writeError(w, http.StatusUnprocessableEntity, "INVALID_TTL", "ttl_seconds should be in [0, 31536000]"); err != nil {
				log.Printf("write error response: %v", err)
			}
		} else {
			log.Printf("unknown server error: %v", err)
			if err := writeError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "server error"); err != nil {
				log.Printf("write error response: %v", err)
			}
		}
		return
	}

	var status int
	if created {
		status = http.StatusCreated
	} else {
		status = http.StatusOK
	}

	w.WriteHeader(status)
}

func (a *api) deleteKey(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	a.store.Delete(key)
	w.WriteHeader(http.StatusNoContent)
}

func New(store *kv.Store) http.Handler {
	a := api{store: store}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /v1/keys/{key}", a.getKey)
	mux.HandleFunc("PUT /v1/keys/{key}", a.putKey)
	mux.HandleFunc("DELETE /v1/keys/{key}", a.deleteKey)
	return mux
}
