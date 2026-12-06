package event

import (
	"fmt"
	"reflect"
	"sync"
)

const maxFlushWaves = 64

type Dispatcher struct {
	mu          sync.Mutex
	queue       []any
	closed      bool
	subscribers map[reflect.Type][]func(any)
	sealed      bool
}

func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		subscribers: make(map[reflect.Type][]func(any)),
	}
}

func (d *Dispatcher) Seal() {
	d.sealed = true
}

func (d *Dispatcher) Emit(evt any) {
	if evt == nil {
		return
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.queue = append(d.queue, evt)
	d.mu.Unlock()
}

func (d *Dispatcher) Publish(evt any) {
	if evt == nil {
		return
	}
	subs := d.subscribers[reflect.TypeOf(evt)]
	for _, fn := range subs {
		fn(evt)
	}
}

func (d *Dispatcher) Flush() {
	for wave := 0; ; wave++ {
		d.mu.Lock()
		if d.closed || len(d.queue) == 0 {
			d.mu.Unlock()
			return
		}
		if wave >= maxFlushWaves {
			d.queue = nil
			d.mu.Unlock()
			panic(fmt.Sprintf("event dispatcher: exceeded %d flush waves (possible event cycle)", maxFlushWaves))
		}
		batch := d.queue
		d.queue = nil
		d.mu.Unlock()

		for _, evt := range batch {
			subs := d.subscribers[reflect.TypeOf(evt)]
			for _, fn := range subs {
				fn(evt)
			}
		}
	}
}

func (d *Dispatcher) Close() {
	d.mu.Lock()
	d.closed = true
	d.queue = nil
	d.mu.Unlock()
}

func On[T any](d *Dispatcher, fn func(T)) {
	if d.sealed {
		panic("event dispatcher: cannot register subscribers after dispatcher is sealed")
	}
	if fn == nil {
		return
	}
	t := reflect.TypeFor[T]()
	d.subscribers[t] = append(d.subscribers[t], func(raw any) {
		fn(raw.(T))
	})
}
