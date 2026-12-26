package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bytedance/sonic"

	"interview-agent/internal/const"
	"interview-agent/internal/entity"
	"interview-agent/internal/rag"
)

func TestOfflineDatasetAndManifest(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "manifest.json")
	dataset := filepath.Join(dir, "out", "dataset.json")
	questions := []entity.BankQuestion{{Content: "请简述 Go channel？", Reference: "并发通信"}, {Content: strings.Repeat("字", 81)}}
	entries := assignIDs(questions, "go", "go.md", 2)
	if entries[0].ID != "eval_go_003" || entries[1].ID != questions[1].ID || entries[1].ContentPreview != strings.Repeat("字", 80)+"..." {
		t.Fatalf("unexpected manifest: %+v", entries)
	}
	raw, err := sonic.ConfigStd.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DASHSCOPE_API_KEY", "")
	if err := Run(t.Context(), []string{"--gen-dataset", "--manifest", manifest, "--dataset", dataset}); err != nil {
		t.Fatal(err)
	}
	samples, err := LoadEvalDataset(dataset)
	if err != nil || len(samples) != 2 || samples[0].RelevantDocIDs[0] != questions[0].ID || samples[0].Query != "Go channel" {
		t.Fatalf("samples=%+v err=%v", samples, err)
	}
	idx := rag.NewBM25Manager(consts.EvalTopK)
	if err := loadBM25FromManifest(idx, manifest, "eval_user_v2"); err != nil {
		t.Fatal(err)
	}
	docs, err := idx.Retrieve(t.Context(), "eval_user_v2", "Go")
	if err != nil || len(docs) != 1 || docs[0].ID != questions[0].ID {
		t.Fatalf("docs=%v err=%v", docs, err)
	}
	// 其他命名空间（包括默认 eval_user）不应读到这份索引。
	if docs, err := idx.Retrieve(t.Context(), consts.EvalUserID, "Go"); err != nil || len(docs) != 0 {
		t.Fatalf("unexpected cross-namespace docs=%v err=%v", docs, err)
	}
}

func TestEvalHelpAndInvalidManifest(t *testing.T) {
	if err := Run(t.Context(), []string{"-h"}); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), []string{"--gen-dataset", "--manifest", filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("missing manifest should fail")
	}
	if err := Run(t.Context(), []string{"--gen-dataset", "-user", "  "}); err == nil {
		t.Fatal("empty eval user should fail")
	}
}
