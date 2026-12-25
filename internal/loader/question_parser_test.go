package loader

import "testing"

func TestValidateQuestionEnums(t *testing.T) {
	for _, tc := range []struct {
		difficulty string
		typ        string
		valid      bool
	}{
		{"easy", "basic", true},
		{" MEDIUM ", " Project ", true},
		{"hard", "design", true},
		{"medium", "algorithm", true},
		{"unknown", "basic", false},
		{"easy", "experience", false},
	} {
		q := ParsedQuestion{
			Content:    "什么是 Go 的接口？",
			Reference:  "接口定义了一组方法。",
			Difficulty: tc.difficulty,
			Type:       tc.typ,
			Skills:     []string{"Go"},
		}
		if err := validateQuestion(&q); (err == nil) != tc.valid {
			t.Errorf("difficulty=%q type=%q: valid=%t, err=%v", tc.difficulty, tc.typ, tc.valid, err)
		}
	}
}
