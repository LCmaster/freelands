package command

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
)

var (
	ErrInvalidCommand = errors.New("command: invalid command")
	ErrUnhandled      = errors.New("command: no handler registered")
	ErrClosed         = errors.New("command: dispatcher closed")
)

type Dispatcher struct {
	mu       sync.Mutex
	queue    []QueuedCommand
	closed   bool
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
	if t.Kind() == reflect.Interface {
		panic(fmt.Sprintf("command dispatcher: command type %s must be a concrete value type", t))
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
		return fmt.Errorf("%w: nil command", ErrInvalidCommand)
	}
	t := reflect.TypeOf(cmd)
	if t.Kind() == reflect.Pointer {
		return fmt.Errorf("%w: command %s must be a value type", ErrInvalidCommand, t)
	}
	name := cmd.CommandName()
	if name == "" {
		return fmt.Errorf("%w: command %s returned empty CommandName", ErrInvalidCommand, t)
	}
	h, ok := d.handlers[t]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnhandled, name)
	}
	return h(cmd)
}

func (d *Dispatcher) Submit(cmd Command) <-chan error {
	reply := make(chan error, 1)
	d.Enqueue(QueuedCommand{
		Command: cmd,
		Reply:   reply,
	})
	return reply
}

func (d *Dispatcher) Enqueue(item QueuedCommand) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		deliverReply(item.Reply, ErrClosed)
		return
	}
	d.queue = append(d.queue, item)
	d.mu.Unlock()
}

func (d *Dispatcher) Flush() {
	d.mu.Lock()
	if len(d.queue) == 0 {
		d.mu.Unlock()
		return
	}
	batch := d.queue
	d.queue = nil
	d.mu.Unlock()

	for _, item := range batch {
		err := d.Dispatch(item.Command)
		deliverReply(item.Reply, err)
	}
}

func (d *Dispatcher) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	pending := d.queue
	d.queue = nil
	d.mu.Unlock()

	for _, item := range pending {
		deliverReply(item.Reply, ErrClosed)
	}
}

func deliverReply(reply chan error, err error) {
	if reply == nil {
		return
	}
	select {
	case reply <- err:
	default:
	}
}
