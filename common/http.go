package common

import (
	"encoding/json"
	"net/http"
)

// WriteJSON 写出 JSON 响应
func WriteJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
