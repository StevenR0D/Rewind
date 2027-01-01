package queue

import (
	"sync/atomic"

	"log"

	"github.com/stevenrodriguez/rewind/internal/sanitizer"
	"github.com/stevenrodriguez/rewind/internal/store"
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

func (self *Queue) BatchWriter(db *store.Store) {

	for capture := range self.channel {
		c := sanitizer.Capture(capture)
		err := db.InsertCapture(c)
		if err != nil {
			log.Printf("error inserting capture: %v", err)
		}
	}
}
