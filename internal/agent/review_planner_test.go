package agent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"interview-agent/internal/config"
	"interview-agent/internal/mcp"
)

// 复习规划与普通聊天共用模型，只有 ReAct 请求应携带 GitHub 工具。
func TestReviewPlannerToolIsolation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct{ Name string }
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply := "no tools"
		if len(req.Tools) > 0 {
			reply = req.Tools[0].Function.Name
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%q},"finish_reason":"stop"}]}`, reply)
	}))
	defer server.Close()

	shared, err := config.NewChatModel(t.Context(), &config.Config{
		LLM: config.LLMConfig{BaseURL: server.URL, APIKey: "test", Model: "test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	planner := NewReviewPlanner(shared)
	planner.SetGitHubSearcher(&mcp.GitHubSearcher{})
	got, err := planner.generateWithReactAgent(t.Context(), "生成复习计划")
	if err != nil || got != "search_github_repos" {
		t.Fatalf("review tools = %q, err = %v", got, err)
	}

	got, err = NewChatAgent(shared).Chat(t.Context(), nil, "你好")
	if err != nil || got != "no tools" {
		t.Fatalf("chat tools = %q, err = %v", got, err)
	}
}
