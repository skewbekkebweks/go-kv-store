package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestRecoveryMiddleware(t *testing.T) {
	handler := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	}))
	handler = recoveryMiddleware(handler)

	recorder := serveRequest(t, handler, http.MethodGet, "/", nil)

	response := recorder.Result()
	defer response.Body.Close()

	requireStatus(t, recorder, http.StatusInternalServerError)

	expectedContentType := "application/json"
	if contentType := response.Header.Get("Content-Type"); contentType != expectedContentType {
		t.Fatalf("Content-Type. expected: %s, actual: %s", expectedContentType, contentType)
	}

	expected := errorResponse{
		Code:    "INTERNAL_SERVER_ERROR",
		Message: "server error",
	}

	var actual errorResponse
	if err := json.NewDecoder(response.Body).Decode(&actual); err != nil {
		t.Fatalf("can't decode JSON: %v", err)
	}
	if expected != actual {
		t.Fatalf("expected: %v, actual: %v", expected, actual)
	}
}
