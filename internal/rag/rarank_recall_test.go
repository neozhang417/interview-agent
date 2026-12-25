package rag_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	milvus "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	milvusEntity "github.com/milvus-io/milvus-sdk-go/v2/entity"

	"interview-agent/internal/config"
	"interview-agent/internal/entity"
	"interview-agent/internal/rag"
)

func TestMultiRecall(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir("../..")
	_ = godotenv.Load()
	cfg, err := config.Load()
	check(err)
	ctx := t.Context()

	// 初始化 Embedding、Milvus、BM25
	milvusStore, err := config.NewMilvusStore(ctx, cfg, 10)
	check(err)
	defer milvusStore.Close()

	const file = "data/questions/test.json"
	data, err := os.ReadFile(file)
	check(err)
	var questions []entity.BankQuestion
	check(json.Unmarshal(data, &questions))

	// 两路共用本次测试的题库
	user := "test_" + uuid.NewString()
	docs := rag.QuestionDocuments(user, file, questions)
	for _, doc := range docs {
		doc.ID = user + "_" + doc.ID
	}
	defer milvusStore.DeleteByUserID(ctx, user)
	_, err = milvusStore.Store(ctx, docs)
	check(err)
	bm25 := rag.NewBM25Retriever(10)
	bm25.IndexDocuments(docs)

	// 多路召回，RRF 融合后保留 Top 20
	multi := rag.NewMultiRetriever([]retriever.Retriever{milvusStore, bm25}, 20)
	query := "Go 语言的 Goroutine 调度机制"
	fused, err := multi.Retrieve(ctx, query,
		milvus.WithFilter(fmt.Sprintf("user_id == %q", user)),
		milvus.WithSearchQueryOptFn(client.WithSearchQueryConsistencyLevel(milvusEntity.ClStrong)),
	)
	check(err)
	fmt.Printf("RRF 融合后: %d 条结果\n", len(fused))
	for _, doc := range fused {
		score, _ := doc.MetaData["_rrf_score"].(float64)
		fmt.Printf("  [%.12f] %s - %.40s\n", score, strings.TrimPrefix(doc.ID, user+"_"), doc.Content)
	}

	// LLM Rerank
	chatModel, err := config.NewChatModel(ctx, cfg)
	check(err)
	reranker := rag.NewReranker(chatModel, 3)
	top3, err := reranker.Rerank(ctx, query, fused)
	check(err)
	fmt.Println("\nRerank 后 Top3:")
	for i, doc := range top3 {
		fmt.Printf("  #%d [%s] %.40s\n", i+1, strings.TrimPrefix(doc.ID, user+"_"), doc.Content)
	}
}
