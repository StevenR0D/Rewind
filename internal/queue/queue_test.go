package queue

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stevenrodriguez/rewind/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func countSaved(t *testing.T, s *store.Store) int {
	t.Helper()
	captures, err := s.ListCaptures(1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(captures)
}

func enqueue(t *testing.T, q *Queue, count int) {
	t.Helper()
	for i := range count {
		if !q.Enqueue(store.Capture{ID: fmt.Sprint(i), Method: "GET", Path: "/"}) {
			t.Fatal("queue is full")
		}
	}
}

// Two full batches and a part-full one. Closing the channel must save all three.
func TestBatchWriterSavesEverythingOnClose(t *testing.T) {
	s := openTestStore(t)
	q := NewQueue(256)

	count := batchSize*2 + 7
	enqueue(t, q, count)
	close(q.channel)
	q.BatchWriter(s)

	if got := countSaved(t, s); got != count {
		t.Errorf("saved %d, want %d", got, count)
	}
}

// Too few captures to fill a batch. The ticker must save them anyway.
func TestBatchWriterSavesSmallBatchOnTick(t *testing.T) {
	s := openTestStore(t)
	q := NewQueue(256)

	done := make(chan struct{})
	go func() {
		q.BatchWriter(s)
		close(done)
	}()

	enqueue(t, q, 3)
	deadline := time.Now().Add(5 * time.Second)
	for countSaved(t, s) != 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := countSaved(t, s); got != 3 {
		t.Errorf("saved %d, want 3", got)
	}

	// Stop the writer before the database is closed.
	close(q.channel)
	<-done
}
