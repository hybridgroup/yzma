package download

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestDefaultProgressTrackerUnknownAndOutOfRangeSizes(t *testing.T) {
	tracker := DefaultProgressTracker()

	cases := []struct {
		name        string
		currentSize int64
		totalSize   int64
		payload     []byte
	}{
		{name: "zero total size", currentSize: 0, totalSize: 0, payload: []byte("abc")},
		{name: "negative total size", currentSize: 0, totalSize: -1, payload: []byte("abc")},
		{name: "current exceeds total", currentSize: 2048, totalSize: 1024, payload: []byte("extra")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc := tracker.TrackProgress("model.gguf", tc.currentSize, tc.totalSize, io.NopCloser(bytes.NewReader(tc.payload)))
			if rc == nil {
				t.Fatal("TrackProgress returned nil for active stream")
			}
			if _, err := io.ReadAll(rc); err != nil {
				t.Fatalf("ReadAll: %v", err)
			}
			if err := rc.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
		})
	}

	if got := tracker.TrackProgress("done.gguf", 100, 100, io.NopCloser(bytes.NewReader(nil))); got != nil {
		t.Fatalf("expected nil for already completed stream, got %v", got)
	}
}

func TestDefaultProgressTrackerConcurrentDownloads(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("chunked-body-" + r.URL.Path))
	}))
	defer server.Close()

	tracker := DefaultProgressTracker()
	dir := t.TempDir()

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range 4 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			url := server.URL + "/file-" + string(rune('a'+idx)) + ".bin"
			errs[idx] = GetModelWithContext(context.Background(), url, filepath.Join(dir, string(rune('a'+idx))), tracker)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("download %d failed: %v", i, err)
		}
		name := "file-" + string(rune('a'+i)) + ".bin"
		got, err := os.ReadFile(filepath.Join(dir, string(rune('a'+i)), name))
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if string(got) != "chunked-body-/"+name {
			t.Fatalf("content %d = %q", i, got)
		}
	}
}
