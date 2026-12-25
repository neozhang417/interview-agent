package rag_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"interview-agent/internal/config"
	"interview-agent/internal/entity"
	"interview-agent/internal/rag"
)

func TestRAGDemo(t *testing.T) {
	t.Chdir("../..")
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const file = "data/questions/test.json"
	user := "test_user_" + uuid.NewString()

	// 创建 Embedding 客户端
	embedder, err := rag.NewEmbedder(ctx, cfg.LLM.APIKey, cfg.LLM.BaseURL, cfg.LLM.EmbeddingModel)
	if err != nil {
		t.Fatal(err)
	}

	// 创建 Milvus Store
	store, err := rag.NewMilvusStore(ctx, cfg.Milvus.Addr, embedder, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// 加载题库到 Milvus
	if err := store.LoadQuestionsFromFile(ctx, user, file); err != nil {
		t.Fatal(err)
	}
	defer store.DeleteByUserID(ctx, user)
	fmt.Println("题库加载成功")

	// 向量检索测试
	time.Sleep(3 * time.Second) // 等待新写入的数据可见
	docs, err := store.RetrieveByUser(ctx, user, "Go 并发编程")
	if err != nil {
		t.Fatal(err)
	}
	printDemoQuestions("向量", docs)

	// BM25 检索测试
	bm25 := rag.NewBM25Retriever(10)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var questions []entity.BankQuestion
	if err := json.Unmarshal(data, &questions); err != nil {
		t.Fatal(err)
	}
	bm25.IndexDocuments(rag.QuestionDocuments(user, file, questions))
	results, err := bm25.Retrieve(ctx, "Goroutine 线程 区别")
	if err != nil {
		t.Fatal(err)
	}
	printDemoQuestions("BM25", results)
}

func printDemoQuestions(method string, docs []*schema.Document) {
	fmt.Printf("%s检索返回 %d 条结果\n", method, len(docs))
	for _, doc := range docs {
		question, _, _ := strings.Cut(doc.Content, "\n参考答案：")
		fmt.Printf("  - [%s] %s\n", doc.ID, question)
	}
}
