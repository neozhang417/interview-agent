package rag

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestRRFFusionOrder(t *testing.T) {
	a := &schema.Document{ID: "a"}
	b := &schema.Document{ID: "b"}

	// 两路排名互换，分数完全相同，截取 Top1 时应保留 a。
	got := NewMultiRetriever(nil, 1).rrfFusion([][]*schema.Document{
		{b, a},
		{a, b},
	})
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("同分时应优先保留 a，实际结果 %v", got)
	}

	// b 排名 (2,5)，a 排名 (3,4)，显示均为 0.0315，但 b 的实际分数更高。
	got = NewMultiRetriever(nil, 2).rrfFusion([][]*schema.Document{
		{{ID: "c"}, b, a},
		{{ID: "d"}, {ID: "e"}, {ID: "f"}, a, b},
	})
	if len(got) != 2 || got[0].ID != "b" || got[1].ID != "a" {
		t.Fatalf("分数不同时应按分数降序排列，实际结果 %v", got)
	}
}
