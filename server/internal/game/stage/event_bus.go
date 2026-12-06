package stage

import (
	"fmt"
	"reflect"
	"sync"
)

const maxFlushWaves = 64

type EventBus struct {
	mu          sync.Mutex
	queue       []any
	closed      bool
	subscribers map[reflect.Type][]func(any)
	sealed      bool
}

func NewEventBus() *EventBus {
	return &EventBus{
		subscribers: make(map[reflect.Type][]func(any)),
	}
}

func (b *EventBus) Seal() {
	b.sealed = true
}

func (b *EventBus) Emit(evt any) {
	if evt == nil {
		return
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.queue = append(b.queue, evt)
	b.mu.Unlock()
}

func (b *EventBus) Publish(evt any) {
	if evt == nil {
		return
	}
	subs := b.subscribers[reflect.TypeOf(evt)]
	for _, fn := range subs {
		fn(evt)
	}
}

func (b *EventBus) Flush() {
	for wave := 0; ; wave++ {
		b.mu.Lock()
		if b.closed || len(b.queue) == 0 {
			b.mu.Unlock()
			return
		}
		if wave >= maxFlushWaves {
			b.queue = nil
			b.mu.Unlock()
			panic(fmt.Sprintf("event bus: exceeded %d flush waves (possible event cycle)", maxFlushWaves))
		}
		batch := b.queue
		b.queue = nil
		b.mu.Unlock()

		for _, evt := range batch {
			subs := b.subscribers[reflect.TypeOf(evt)]
			for _, fn := range subs {
				fn(evt)
			}
		}
	}
}

func (b *EventBus) Close() {
	b.mu.Lock()
	b.closed = true
	b.queue = nil
	b.mu.Unlock()
}

func On[T any](b *EventBus, fn func(T)) {
	if b.sealed {
		panic("event bus: cannot register subscribers after bus is sealed")
	}
	if fn == nil {
		return
	}
	t := reflect.TypeFor[T]()
	b.subscribers[t] = append(b.subscribers[t], func(raw any) {
		fn(raw.(T))
	})
}
