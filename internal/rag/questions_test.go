package rag

import (
	"fmt"
	"sync"
	"testing"

	"interview-agent/internal/entity"
)

func TestReplaceFileKeepsOtherSourcesAndUsers(t *testing.T) {
	index := NewBM25Manager(10)
	put := func(user, file, id string) {
		docs := QuestionDocuments(user, file, []entity.BankQuestion{{ID: id, Content: "topic " + id, Reference: "reference", FollowUps: []string{"follow"}}})
		index.ReplaceFile(user, file, docs)
	}
	put("alice", "a.md", "old")
	put("alice", "b.md", "other")
	put("bob", "a.md", "bob")
	put("alice", "a.md", "new")
	put("alice", "a.md", "new")
	for _, tc := range []struct{ user, query, id string }{
		{"alice", "old", ""}, {"alice", "new", "new"}, {"alice", "other", "other"},
		{"bob", "topic", "bob"}, {"alice", "bob", ""},
	} {
		docs, err := index.Retrieve(t.Context(), tc.user, tc.query)
		if err != nil {
			t.Fatal(err)
		}
		if tc.id == "" && len(docs) == 0 {
			continue
		}
		if len(docs) != 1 || docs[0].ID != tc.id || docs[0].MetaData["user_id"] != tc.user {
			t.Errorf("retrieve %s/%s = %v", tc.user, tc.query, docs)
		}
	}
}

func TestConcurrentBM25Access(t *testing.T) {
	index := NewBM25Manager(20)
	original := QuestionDocuments("alice", "base", []entity.BankQuestion{{ID: "base", Content: "shared"}})
	index.ReplaceDocuments("alice", original)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			id := fmt.Sprintf("q%d", i)
			for range 8 {
				index.ReplaceFile("alice", id, QuestionDocuments("alice", id, []entity.BankQuestion{{ID: id, Content: "shared"}}))
				docs, err := index.Retrieve(t.Context(), "alice", "shared")
				if err != nil || len(docs) == 0 {
					t.Errorf("missing base: %v", err)
					return
				}
				docs[0].MetaData["caller"] = id
			}
		})
	}
	wg.Wait()
	docs, err := index.Retrieve(t.Context(), "alice", "shared")
	if err != nil || len(docs) != 9 {
		t.Fatalf("docs=%d err=%v", len(docs), err)
	}
	for _, d := range docs {
		if d.MetaData["caller"] != nil {
			t.Errorf("leaked caller metadata: %v", d.MetaData)
		}
	}
	if _, ok := original[0].MetaData["_bm25_score"]; ok {
		t.Error("scoring mutated indexed metadata")
	}
}
