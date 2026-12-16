package config

import "testing"

func TestWebPort(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "test")
	t.Setenv("REDIS_DB", "0")
	for input, want := range map[string]string{"": "9090", "8081": "8081"} {
		t.Setenv("WEB_PORT", input)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.WebPort != want {
			t.Errorf("port=%q, want %q", cfg.WebPort, want)
		}
	}
}
