package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"interview-agent/internal/graph"
)

func TestPastedInterviewInput(t *testing.T) {
	input := "Go 后端\n分布式系统\nEND\n实习经历\nEND\n第一行\n第二行\nEND\n QUIT \n下一条\nEND\n"
	term := New(strings.NewReader(input), io.Discard, graph.OrchestratorConfig{})
	jd, err := term.readDocument(t.Context(), "JD", true)
	if err != nil || jd != "Go 后端\n分布式系统" {
		t.Fatalf("JD = %q, err = %v", jd, err)
	}
	resume, err := term.readDocument(t.Context(), "简历", false)
	if err != nil || resume != "实习经历" {
		t.Fatalf("resume = %q, err = %v", resume, err)
	}
	answer := term.callbacks().GetUserAnswer
	if got, err := answer(); err != nil || got != "第一行\n第二行" {
		t.Fatalf("answer = %q, err = %v", got, err)
	}
	if _, err := answer(); !errors.Is(err, graph.ErrUserQuit) {
		t.Fatalf("quit = %v", err)
	}
	if got, err := answer(); err != nil || got != "下一条" {
		t.Fatalf("after quit = %q, err = %v", got, err)
	}
	if _, err := answer(); !errors.Is(err, graph.ErrUserQuit) {
		t.Fatalf("EOF = %v", err)
	}
}

func TestChatResumesAfterEmptyJD(t *testing.T) {
	var out bytes.Buffer
	term := New(strings.NewReader("开始面试\nEND\nquit\n"), &out, graph.OrchestratorConfig{})
	if err := term.Chat(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "取消面试") || !strings.Contains(out.String(), "再见") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestOversizedLineIsReported(t *testing.T) {
	term := New(strings.NewReader(strings.Repeat("x", 1<<20)), io.Discard, graph.OrchestratorConfig{})
	if _, err := term.readAnswer(); err == nil || errors.Is(err, graph.ErrUserQuit) {
		t.Fatalf("expected input error, got %v", err)
	}
}

func TestTerminalPreservesPromptAndMultilineContent(t *testing.T) {
	var out bytes.Buffer
	term := New(strings.NewReader(""), &out, graph.OrchestratorConfig{})
	if err := term.Chat(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "\n你: ") {
		t.Fatalf("expected inline prompt, got %q", out.String())
	}
	out.Reset()
	term.callbacks().OnReport("报告\n第二行")
	want := "\n" + strings.Repeat("=", 60) + "\n报告\n第二行\n"
	if out.String() != want {
		t.Fatalf("report = %q, want %q", out.String(), want)
	}
}
