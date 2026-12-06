package events

import (
	"reflect"
	"sync"
)

type subscription struct {
	id uint64
	fn func(any)
}

type Bus struct {
	mu     sync.RWMutex
	nextID uint64
	closed bool
	subs   map[reflect.Type][]subscription
}

func NewBus() *Bus {
	return &Bus{
		subs: make(map[reflect.Type][]subscription),
	}
}

func On[T any](b *Bus, fn func(T)) func() {
	if b == nil || fn == nil {
		return func() {}
	}

	t := reflect.TypeFor[T]()
	wrapped := func(raw any) {
		fn(raw.(T))
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return func() {}
	}
	b.nextID++
	id := b.nextID
	b.subs[t] = append(b.subs[t], subscription{id: id, fn: wrapped})
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.remove(t, id)
		})
	}
}

func (b *Bus) remove(t reflect.Type, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	list := b.subs[t]
	for i, sub := range list {
		if sub.id == id {
			list[i] = list[len(list)-1]
			list[len(list)-1] = subscription{}
			list = list[:len(list)-1]
			if len(list) == 0 {
				delete(b.subs, t)
			} else {
				b.subs[t] = list
			}
			return
		}
	}
}

// Publish snapshots matching handlers under RLock and invokes them outside the
// lock so nested Publish calls and unsubscribes never deadlock.
func (b *Bus) Publish(evt any) {
	if b == nil || evt == nil {
		return
	}

	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return
	}
	list := b.subs[reflect.TypeOf(evt)]
	if len(list) == 0 {
		b.mu.RUnlock()
		return
	}
	fns := make([]func(any), len(list))
	for i, sub := range list {
		fns[i] = sub.fn
	}
	b.mu.RUnlock()

	for _, fn := range fns {
		fn(evt)
	}
}

func (b *Bus) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.closed = true
	b.subs = nil
	b.mu.Unlock()
}
