package command_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/command"
)

type testCmd struct {
	Value int
}

func (testCmd) CommandName() string { return "test.cmd" }

type otherCmd struct {
	Label string
}

func (otherCmd) CommandName() string { return "test.other" }

type emptyNameCmd struct{}

func (emptyNameCmd) CommandName() string { return "" }

type pointerCmd struct{}

func (*pointerCmd) CommandName() string { return "test.pointer" }

type ifaceCmd interface {
	command.Command
	Marker()
}

func TestHandleAndSubmitTypedCommands(t *testing.T) {
	d := command.NewDispatcher()
	var got testCmd
	command.Handle(d, func(cmd testCmd) error {
		got = cmd
		return nil
	})
	d.Seal()

	reply := d.Submit(testCmd{Value: 42})
	d.Flush()

	if err := <-reply; err != nil {
		t.Fatalf("unexpected dispatch error: %v", err)
	}
	if got.Value != 42 {
		t.Fatalf("expected handled value 42, got %d", got.Value)
	}
}

func TestQueuedUnregisteredCommand(t *testing.T) {
	d := command.NewDispatcher()
	d.Seal()

	reply := d.Submit(otherCmd{Label: "missing"})
	d.Flush()

	if err := <-reply; !errors.Is(err, command.ErrUnhandled) {
		t.Fatalf("expected ErrUnhandled, got %v", err)
	}
}

func TestQueuedInvalidCommands(t *testing.T) {
	d := command.NewDispatcher()
	d.Seal()

	var typedNilPtr *pointerCmd
	cases := []struct {
		name string
		cmd  command.Command
	}{
		{name: "nil interface", cmd: nil},
		{name: "pointer command", cmd: &pointerCmd{}},
		{name: "typed nil pointer command", cmd: typedNilPtr},
		{name: "empty command name", cmd: emptyNameCmd{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply := d.Submit(tc.cmd)
			d.Flush()
			if err := <-reply; !errors.Is(err, command.ErrInvalidCommand) {
				t.Fatalf("expected ErrInvalidCommand, got %v", err)
			}
		})
	}
}

func TestHandleRegistrationPanicsAndPreservesExistingHandler(t *testing.T) {
	t.Run("duplicate registration panics and preserves original", func(t *testing.T) {
		d := command.NewDispatcher()
		calls := 0
		command.Handle(d, func(cmd testCmd) error {
			calls++
			return nil
		})

		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			command.Handle(d, func(cmd testCmd) error {
				return errors.New("replacement should not run")
			})
		}()
		if !panicked {
			t.Fatal("expected duplicate registration to panic")
		}

		reply := d.Submit(testCmd{Value: 1})
		d.Flush()
		if err := <-reply; err != nil {
			t.Fatalf("expected original handler to succeed, got %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected original handler to run once, got %d", calls)
		}
	})

	t.Run("sealed dispatcher panics", func(t *testing.T) {
		d := command.NewDispatcher()
		d.Seal()
		assertPanics(t, func() {
			command.Handle(d, func(testCmd) error { return nil })
		})
	})

	t.Run("nil handler panics", func(t *testing.T) {
		d := command.NewDispatcher()
		assertPanics(t, func() {
			command.Handle[testCmd](d, nil)
		})
	})

	t.Run("pointer command type panics", func(t *testing.T) {
		d := command.NewDispatcher()
		assertPanics(t, func() {
			command.Handle(d, func(*pointerCmd) error { return nil })
		})
	})

	t.Run("interface command type panics", func(t *testing.T) {
		d := command.NewDispatcher()
		assertPanics(t, func() {
			command.Handle(d, func(ifaceCmd) error { return nil })
		})
	})

	t.Run("empty CommandName panics", func(t *testing.T) {
		d := command.NewDispatcher()
		assertPanics(t, func() {
			command.Handle(d, func(emptyNameCmd) error { return nil })
		})
	})
}

func TestHandlerErrorPropagationAndOrder(t *testing.T) {
	d := command.NewDispatcher()
	sentinel := errors.New("boom")

	var order []int
	command.Handle(d, func(cmd testCmd) error {
		order = append(order, cmd.Value)
		if cmd.Value < 0 {
			return fmt.Errorf("bad value: %w", sentinel)
		}
		return nil
	})
	d.Seal()

	r1 := d.Submit(testCmd{Value: 1})
	r2 := d.Submit(testCmd{Value: -5})
	r3 := d.Submit(testCmd{Value: 2})
	r4 := d.Submit(otherCmd{Label: "unhandled"})

	d.Flush()

	if len(order) != 3 || order[0] != 1 || order[1] != -5 || order[2] != 2 {
		t.Fatalf("unexpected execution order: %v", order)
	}
	if err := <-r1; err != nil {
		t.Fatalf("expected nil for cmd 1, got %v", err)
	}
	if err := <-r2; !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error for cmd 2, got %v", err)
	}
	if err := <-r3; err != nil {
		t.Fatalf("expected nil for cmd 3, got %v", err)
	}
	if err := <-r4; !errors.Is(err, command.ErrUnhandled) {
		t.Fatalf("expected ErrUnhandled for cmd 4, got %v", err)
	}
}

func TestUnreadReplyChannelDoesNotBlockFlush(t *testing.T) {
	d := command.NewDispatcher()
	command.Handle(d, func(cmd testCmd) error {
		return nil
	})
	d.Seal()

	unbuffered := make(chan error)
	d.Enqueue(command.QueuedCommand{Command: testCmd{Value: 1}, Reply: unbuffered})
	d.Enqueue(command.QueuedCommand{Command: testCmd{Value: 2}, Reply: nil})
	bufferedUnread := d.Submit(testCmd{Value: 3})
	_ = bufferedUnread

	d.Flush()
}

func TestConcurrentSubmitAndFlush(t *testing.T) {
	d := command.NewDispatcher()
	var sum int
	command.Handle(d, func(cmd testCmd) error {
		sum += cmd.Value
		return nil
	})
	d.Seal()

	const workers = 8
	const perWorker = 25
	replies := make([]<-chan error, 0, workers*perWorker)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range perWorker {
				ch := d.Submit(testCmd{Value: 1})
				mu.Lock()
				replies = append(replies, ch)
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	d.Flush()

	if sum != workers*perWorker {
		t.Fatalf("expected sum %d, got %d", workers*perWorker, sum)
	}
	for i, ch := range replies {
		if err := <-ch; err != nil {
			t.Fatalf("reply %d failed: %v", i, err)
		}
	}
}

func TestCloseDeliversErrClosedToPendingAndFutureCommands(t *testing.T) {
	d := command.NewDispatcher()
	command.Handle(d, func(cmd testCmd) error {
		return nil
	})
	d.Seal()

	pending := d.Submit(testCmd{Value: 1})
	d.Close()

	if err := <-pending; !errors.Is(err, command.ErrClosed) {
		t.Fatalf("expected ErrClosed for pending command, got %v", err)
	}

	after := d.Submit(testCmd{Value: 2})
	if err := <-after; !errors.Is(err, command.ErrClosed) {
		t.Fatalf("expected ErrClosed for post-close command, got %v", err)
	}
}

func TestFlushAfterCloseDoesNotExecuteCommands(t *testing.T) {
	d := command.NewDispatcher()
	called := 0
	command.Handle(d, func(cmd testCmd) error {
		called++
		return nil
	})
	d.Seal()

	pending := d.Submit(testCmd{Value: 1})
	d.Close()
	d.Flush()

	if called != 0 {
		t.Fatalf("expected handler not to run after Close, ran %d times", called)
	}
	if err := <-pending; !errors.Is(err, command.ErrClosed) {
		t.Fatalf("expected ErrClosed, got %v", err)
	}
}

func TestConcurrentSubmitFlushAndClose(t *testing.T) {
	d := command.NewDispatcher()
	command.Handle(d, func(cmd testCmd) error {
		return nil
	})
	d.Seal()

	const submitters = 8
	const perSubmitter = 50
	replies := make(chan (<-chan error), submitters*perSubmitter)

	var submitWG sync.WaitGroup
	for range submitters {
		submitWG.Add(1)
		go func() {
			defer submitWG.Done()
			for i := range perSubmitter {
				replies <- d.Submit(testCmd{Value: i})
			}
		}()
	}

	stopFlush := make(chan struct{})
	flushDone := make(chan struct{})
	go func() {
		defer close(flushDone)
		for {
			d.Flush()
			select {
			case <-stopFlush:
				d.Flush()
				return
			default:
			}
		}
	}()

	time.Sleep(2 * time.Millisecond)
	d.Close()
	d.Close()

	submitWG.Wait()
	close(stopFlush)
	<-flushDone
	close(replies)

	for ch := range replies {
		select {
		case err := <-ch:
			if err != nil && !errors.Is(err, command.ErrClosed) {
				t.Fatalf("unexpected error from concurrent submit/close: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for reply after concurrent Close")
		}
	}
}

func TestDispatcherHasNoDirectDispatchMethod(t *testing.T) {
	typ := reflect.TypeOf(&command.Dispatcher{})
	if _, ok := typ.MethodByName("Dispatch"); ok {
		t.Fatal("Dispatcher must not export Dispatch; all execution must go through the queue")
	}

	var methods []string
	for i := range typ.NumMethod() {
		methods = append(methods, typ.Method(i).Name)
	}
	slices.Sort(methods)
	expected := []string{"Close", "Enqueue", "Flush", "Seal", "Submit"}
	if !slices.Equal(methods, expected) {
		t.Fatalf("unexpected exported Dispatcher methods: got %v, want %v", methods, expected)
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic, got none")
		}
	}()
	fn()
}
