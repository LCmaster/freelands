package command

import (
	"errors"
	"fmt"
	"reflect"
)

var ErrUnhandled = errors.New("command: no handler registered")

type Dispatcher struct {
	handlers map[reflect.Type]func(Command) error
	sealed   bool
}

func NewDispatcher() *Dispatcher {
	return &Dispatcher{
		handlers: make(map[reflect.Type]func(Command) error),
	}
}

func Handle[T Command](d *Dispatcher, fn func(T) error) {
	if d.sealed {
		panic("command dispatcher: cannot register handlers after dispatcher is sealed")
	}
	if fn == nil {
		panic("command dispatcher: cannot register nil handler")
	}
	t := reflect.TypeFor[T]()
	if t.Kind() == reflect.Pointer {
		panic(fmt.Sprintf("command dispatcher: command type %s must be a value type", t))
	}
	var zero T
	name := zero.CommandName()
	if name == "" {
		panic(fmt.Sprintf("command dispatcher: command type %s returned empty CommandName", t))
	}
	if _, exists := d.handlers[t]; exists {
		panic(fmt.Sprintf("command dispatcher: duplicate handler for command %q (%s)", name, t))
	}
	d.handlers[t] = func(raw Command) error {
		return fn(raw.(T))
	}
}

func (d *Dispatcher) Seal() {
	d.sealed = true
}

func (d *Dispatcher) Dispatch(cmd Command) error {
	if cmd == nil {
		return nil
	}
	h, ok := d.handlers[reflect.TypeOf(cmd)]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnhandled, cmd.CommandName())
	}
	return h(cmd)
}

func (d *Dispatcher) Flush(q *Queue, onError func(Command, error)) {
	if q == nil {
		return
	}
	for _, cmd := range q.Drain() {
		if err := d.Dispatch(cmd); err != nil && onError != nil {
			onError(cmd, err)
		}
	}
}
