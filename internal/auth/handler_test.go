package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterInvalidLengths(t *testing.T) {
	handler := NewHandler(&Service{})
	for _, tc := range []struct {
		name string
		body string
		want error
	}{
		{"username", `{"username":"短","password":"123456"}`, ErrUsernameLength},
		{"password", `{"username":"用户","password":"123"}`, ErrPasswordLength},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/register", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			handler.HandleRegister(rec, req)
			var resp authResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusBadRequest || resp.Error != tc.want.Error() {
				t.Fatalf("status=%d error=%q", rec.Code, resp.Error)
			}
		})
	}
}
