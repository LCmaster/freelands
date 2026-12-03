package event

import "reflect"

type Dispatcher struct {
	queue       []any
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
	d.queue = append(d.queue, evt)
}

func (d *Dispatcher) Flush() {
	for len(d.queue) > 0 {
		batch := d.queue
		d.queue = nil

		for _, evt := range batch {
			subs := d.subscribers[reflect.TypeOf(evt)]
			for _, fn := range subs {
				fn(evt)
			}
		}
	}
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
