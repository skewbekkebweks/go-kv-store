package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

const (
	maxTTLSeconds = 365 * 24 * 60 * 60
	maxBodySize   = 1 << 20
	defaultLimit  = 10
	maxLimit      = 10000
)

type api struct {
	store   *kv.Store
	metrics metrics
}

type metrics struct {
	requestsTotal     atomic.Uint64
	userErrorsTotal   atomic.Uint64
	serverErrorsTotal atomic.Uint64
}

type statusResponse struct {
	Status string `json:"status"`
}

type statsResponse struct {
	RequestsTotal     uint64 `json:"requests_total"`
	UserErrorsTotal   uint64 `json:"user_errors_total"`
	ServerErrorsTotal uint64 `json:"server_errors_total"`
	Keys              int    `json:"keys"`
}

type getKeyResponse struct {
	Key       string     `json:"key"`
	Value     string     `json:"value"`
	Version   uint64     `json:"version"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type putKeyRequest struct {
	Value           string  `json:"value"`
	TTLSeconds      int64   `json:"ttl_seconds"`
	ExpectedVersion *uint64 `json:"expected_version,omitempty"`
}

type patchKeyExpirationRequest struct {
	TTLSeconds int64 `json:"ttl_seconds"`
}

type getKeysResponse struct {
	Keys []string `json:"keys"`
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

func decodeBody[T any](w http.ResponseWriter, r *http.Request, body *T) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(body); err != nil {
		return err
	}

	var check T
	if err := decoder.Decode(&check); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("second JSON value found")
		}
		return err
	}

	return nil
}

func (a *api) healthz(w http.ResponseWriter, r *http.Request) {
	if err := writeJSON(w, http.StatusOK, statusResponse{
		Status: "ok",
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
}

func (a *api) readyz(w http.ResponseWriter, r *http.Request) {
	if err := writeJSON(w, http.StatusOK, statusResponse{
		Status: "ready",
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
}

func (a *api) stats(w http.ResponseWriter, r *http.Request) {
	if err := writeJSON(w, http.StatusOK, statsResponse{
		RequestsTotal:     a.metrics.requestsTotal.Load(),
		UserErrorsTotal:   a.metrics.userErrorsTotal.Load(),
		ServerErrorsTotal: a.metrics.serverErrorsTotal.Load(),
		Keys:              a.store.Len(),
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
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
	var expiresAtPtr *time.Time
	if !value.ExpiresAt.IsZero() {
		expiresAtPtr = &value.ExpiresAt
	}
	if err := writeJSON(w, http.StatusOK, getKeyResponse{
		Key:       key,
		Value:     value.Value,
		Version:   value.Version,
		ExpiresAt: expiresAtPtr,
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
}

func (a *api) putKey(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	var body putKeyRequest
	if err := decodeBody(w, r, &body); err != nil {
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

	var (
		created bool
		err     error
	)
	if body.ExpectedVersion == nil {
		created, err = a.store.Set(key, body.Value, time.Duration(body.TTLSeconds)*time.Second)
	} else {
		created, err = a.store.SetIfVersion(key, body.Value, time.Duration(body.TTLSeconds)*time.Second, *body.ExpectedVersion)
	}
	if err != nil {
		if errors.Is(err, kv.ErrInvalidTTL) {
			if err := writeError(w, http.StatusUnprocessableEntity, "INVALID_TTL", "ttl_seconds should be in [0, 31536000]"); err != nil {
				log.Printf("write error response: %v", err)
			}
		} else if errors.Is(err, kv.ErrVersionConflict) {
			if err := writeError(w, http.StatusConflict, "VERSION_CONFLICT", "incorrect version"); err != nil {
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

func (a *api) patchKeyExpiration(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	var body patchKeyExpirationRequest
	if err := decodeBody(w, r, &body); err != nil {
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

	ok, err := a.store.Expire(key, time.Duration(body.TTLSeconds)*time.Second)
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

	if ok {
		w.WriteHeader(http.StatusNoContent)
	} else {
		if err := writeError(w, http.StatusNotFound, "NOT_FOUND", "key not found"); err != nil {
			log.Printf("write error response: %v", err)
		}
	}
}

func (a *api) getKeys(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	prefix := query.Get("prefix")
	limitStr := query.Get("limit")

	var limit int
	if limitStr == "" {
		limit = defaultLimit
	} else {
		var err error
		limit, err = strconv.Atoi(limitStr)
		if err != nil {
			if err := writeError(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer in [1, 10000]"); err != nil {
				log.Printf("write error response: %v", err)
			}
			return
		}
	}

	if limit <= 0 || limit > maxLimit {
		if err := writeError(w, http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer in [1, 10000]"); err != nil {
			log.Printf("write error response: %v", err)
		}
		return
	}

	if err := writeJSON(w, http.StatusOK, getKeysResponse{
		Keys: a.store.Keys(prefix, limit),
	}); err != nil {
		log.Printf("write success response: %v", err)
	}
}

func New(store *kv.Store) http.Handler {
	a := api{store: store, metrics: metrics{}}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /readyz", a.readyz)
	mux.HandleFunc("GET /stats", a.stats)

	mux.HandleFunc("GET /v1/keys/{key}", a.getKey)
	mux.HandleFunc("PUT /v1/keys/{key}", a.putKey)
	mux.HandleFunc("DELETE /v1/keys/{key}", a.deleteKey)
	mux.HandleFunc("PATCH /v1/keys/{key}/expiration", a.patchKeyExpiration)
	mux.HandleFunc("GET /v1/keys", a.getKeys)

	handler := recoveryMiddleware(mux)
	handler = loggingMiddleware(handler, &a.metrics)
	handler = requestIDMiddleware(handler)
	return handler
}
