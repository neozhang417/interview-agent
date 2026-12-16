package loader

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

func TestConcurrentUploadsWithSameFilename(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			want := fmt.Sprintf("resume %d", i)
			got, err := ParseFileBytes("resume.txt", []byte(want))
			if err != nil || got != want {
				t.Errorf("got %q, want %q, err %v", got, want, err)
			}
		})
	}
	wg.Wait()
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("leftover files: %v, err %v", files, err)
	}
}
