package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

func serveRequest(t *testing.T, handler http.Handler, method, target string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	return recorder
}

func requireStatus(t *testing.T, recorder *httptest.ResponseRecorder, expectedStatus int) {
	t.Helper()

	status := recorder.Result().StatusCode
	if status != expectedStatus {
		t.Fatalf("status. expected: %d, actual: %d. body=%s", expectedStatus, status, recorder.Body.String())
	}
}

func TestGet200(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)
	recorder := serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeyResponse{
		Key:     "a",
		Value:   "123",
		Version: 1,
	}

	var actual getKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestGet404(t *testing.T) {
	store := kv.NewStore()

	handler := New(store)
	recorder := serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusNotFound)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := errorResponse{
		Code:    "NOT_FOUND",
		Message: "key not found",
	}

	var actual errorResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestPut201(t *testing.T) {
	store := kv.NewStore()

	handler := New(store)

	request := putKeyRequest{
		Value:      "123",
		TTLSeconds: 0,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusCreated)

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeyResponse{
		Key:     "a",
		Value:   "123",
		Version: 1,
	}

	var actual getKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestPut200(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := putKeyRequest{
		Value:      "1234",
		TTLSeconds: 0,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeyResponse{
		Key:     "a",
		Value:   "1234",
		Version: 2,
	}

	var actual getKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}

	var expectedVersion uint64 = 2
	request = putKeyRequest{
		Value:           "12345",
		TTLSeconds:      0,
		ExpectedVersion: &expectedVersion,
	}
	body, err = json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder = serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType = "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected = getKeyResponse{
		Key:     "a",
		Value:   "12345",
		Version: 3,
	}

	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestPut422(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := putKeyRequest{
		Value:      "1234",
		TTLSeconds: -1,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusUnprocessableEntity)

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeyResponse{
		Key:     "a",
		Value:   "123",
		Version: 1,
	}

	var actual getKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestPut400(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := struct {
		Value      string `json:"value"`
		TTLSeconds int    `json:"ttl_seconds"`
		Extra      int    `json:"extra"`
	}{
		Value:      "1234",
		TTLSeconds: 0,
		Extra:      0,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusBadRequest)
}

func TestPut413(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := putKeyRequest{
		Value:      strings.Repeat("a", maxBodySize),
		TTLSeconds: 0,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusRequestEntityTooLarge)
}

func TestPut409(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	var expectedVersion uint64 = 0
	request := putKeyRequest{
		Value:           "1234",
		TTLSeconds:      0,
		ExpectedVersion: &expectedVersion,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPut, "/v1/keys/a", bytes.NewReader(body))

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusConflict)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expectedError := errorResponse{
		Code:    "VERSION_CONFLICT",
		Message: "incorrect version",
	}

	var actualError errorResponse
	if err := json.NewDecoder(response.Body).Decode(&actualError); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expectedError != actualError {
		t.Fatalf("expected: %v, actual: %v", expectedError, actualError)
	}

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)

	response = recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeyResponse{
		Key:     "a",
		Value:   "123",
		Version: 1,
	}

	var actual getKeyResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestDelete(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	recorder := serveRequest(t, handler, http.MethodDelete, "/v1/keys/a", nil)
	response := recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusNoContent)

	recorder = serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)
	response = recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusNotFound)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := errorResponse{
		Code:    "NOT_FOUND",
		Message: "key not found",
	}

	var actual errorResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}

	recorder = serveRequest(t, handler, http.MethodDelete, "/v1/keys/a", nil)
	response = recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusNoContent)
}

func TestPatchExpiration204(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := patchKeyExpirationRequest{
		TTLSeconds: 100,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPatch, "/v1/keys/a/expiration", bytes.NewReader(body))
	response := recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusNoContent)
}

func TestPatchExpiration404(t *testing.T) {
	store := kv.NewStore()

	handler := New(store)

	request := patchKeyExpirationRequest{
		TTLSeconds: 100,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPatch, "/v1/keys/a/expiration", bytes.NewReader(body))
	response := recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusNotFound)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := errorResponse{
		Code:    "NOT_FOUND",
		Message: "key not found",
	}

	var actual errorResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestPatchExpiration422(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)

	request := patchKeyExpirationRequest{
		TTLSeconds: -1,
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Request can't be created. error: %v", err)
	}

	recorder := serveRequest(t, handler, http.MethodPatch, "/v1/keys/a/expiration", bytes.NewReader(body))
	response := recorder.Result()
	defer response.Body.Close()
	requireStatus(t, recorder, http.StatusUnprocessableEntity)
}

func TestGetKeys(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("abcd", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}
	if _, err := store.Set("abd", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}
	if _, err := store.Set("abe", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}
	if _, err := store.Set("acd", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}

	handler := New(store)
	recorder := serveRequest(t, handler, http.MethodGet, "/v1/keys?prefix=ab&limit=2", nil)

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := getKeysResponse{
		Keys: []string{
			"abcd",
			"abd",
		},
	}

	var actual getKeysResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}

func TestStats(t *testing.T) {
	store := kv.NewStore()
	if _, err := store.Set("a", "123", 0); err != nil {
		t.Fatalf("Fixture can't be created. error: %v", err)
	}
	handler := New(store)

	serveRequest(t, handler, http.MethodGet, "/v1/keys/a", nil)
	serveRequest(t, handler, http.MethodGet, "/v1/keys/b", nil)

	recorder := serveRequest(t, handler, http.MethodGet, "/stats", nil)

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusOK)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := statsResponse{
		RequestsTotal:     2,
		UserErrorsTotal:   1,
		ServerErrorsTotal: 0,
		Keys:              1,
	}

	var actual statsResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}
