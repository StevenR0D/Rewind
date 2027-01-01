package queue

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/stevenrodriguez/rewind/internal/sanitizer"
	"github.com/stevenrodriguez/rewind/internal/store"
)

const (
	batchSize     = 50                     // save when this many captures are waiting
	flushInterval = 100 * time.Millisecond // or when this much time has passed
)

type Queue struct {
	channel         chan store.Capture
	droppedCaptures atomic.Int64
}

func NewQueue(limit int) *Queue {
	return &Queue{
		channel: make(chan store.Capture, limit),
	}
}

func (self *Queue) Enqueue(capture store.Capture) bool {
	select {
	case self.channel <- capture:
		return true
	default:
		self.droppedCaptures.Add(1)
		return false
	}
}

// BatchWriter saves captures in groups, because one transaction for 50 captures
// is much cheaper than 50 separate ones. It returns once the channel is closed
// and everything left in it has been saved.
func (self *Queue) BatchWriter(db *store.Store) {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	batch := make([]store.Capture, 0, batchSize)

	for {
		select {
		case capture, ok := <-self.channel:
			if !ok { // the channel is closed and empty
				saveBatch(db, batch)
				return
			}
			batch = append(batch, sanitizer.Capture(capture))
			if len(batch) == batchSize {
				saveBatch(db, batch)
				batch = batch[:0] // empty the slice but keep its memory
			}

		case <-ticker.C:
			saveBatch(db, batch)
			batch = batch[:0]
		}
	}
}

// saveBatch saves one batch. If that fails, the batch is lost: trying again
// would hold up the captures still waiting in the queue.
func saveBatch(db *store.Store, batch []store.Capture) {
	if len(batch) == 0 {
		return
	}
	if err := db.InsertCaptures(batch); err != nil {
		log.Printf("lost a batch of %d captures: %v", len(batch), err)
	}
}
