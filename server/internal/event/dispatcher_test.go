package event_test

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/LCmaster/freelands/server/internal/event"
)

type pingEvent struct {
	ID int
}

type pongEvent struct {
	ID int
}

type cycleEvent struct {
	Step int
}

func TestEmitAndFlushFIFOAndFanOut(t *testing.T) {
	d := event.NewDispatcher()
	var sub1, sub2 []int

	event.On(d, func(e pingEvent) {
		sub1 = append(sub1, e.ID)
	})
	event.On(d, func(e pingEvent) {
		sub2 = append(sub2, e.ID*10)
	})
	d.Seal()

	d.Emit(nil)
	d.Emit(pingEvent{ID: 1})
	d.Emit(pingEvent{ID: 2})
	d.Emit(pingEvent{ID: 3})

	if len(sub1) != 0 || len(sub2) != 0 {
		t.Fatal("subscribers should not run before Flush")
	}

	d.Flush()

	if !slices.Equal(sub1, []int{1, 2, 3}) {
		t.Fatalf("unexpected sub1 order: %v", sub1)
	}
	if !slices.Equal(sub2, []int{10, 20, 30}) {
		t.Fatalf("unexpected sub2 order: %v", sub2)
	}
}

func TestPublishImmediateAndNilSafe(t *testing.T) {
	d := event.NewDispatcher()
	var got []int

	event.On(d, func(e pingEvent) {
		got = append(got, e.ID)
	})
	d.Seal()

	d.Publish(nil)
	d.Publish(pingEvent{ID: 7})

	if !slices.Equal(got, []int{7}) {
		t.Fatalf("expected immediate delivery [7], got %v", got)
	}
}

func TestFlushCascadingWavesAndCycleGuard(t *testing.T) {
	t.Run("cascading waves drain in single Flush", func(t *testing.T) {
		d := event.NewDispatcher()
		var trace []string

		event.On(d, func(e pingEvent) {
			trace = append(trace, "ping")
			d.Emit(pongEvent{ID: e.ID})
		})
		event.On(d, func(e pongEvent) {
			trace = append(trace, "pong")
		})
		d.Seal()

		d.Emit(pingEvent{ID: 1})
		d.Flush()

		if !slices.Equal(trace, []string{"ping", "pong"}) {
			t.Fatalf("unexpected wave trace: %v", trace)
		}
	})

	t.Run("infinite cycle panics at maxFlushWaves", func(t *testing.T) {
		d := event.NewDispatcher()
		event.On(d, func(e cycleEvent) {
			d.Emit(cycleEvent{Step: e.Step + 1})
		})
		d.Seal()

		d.Emit(cycleEvent{Step: 1})

		defer func() {
			if recover() == nil {
				t.Fatal("expected panic on infinite event cycle")
			}
		}()
		d.Flush()
	})
}

func TestOnSealPanicAndNilIgnored(t *testing.T) {
	d := event.NewDispatcher()
	event.On[pingEvent](d, nil)
	d.Seal()

	d.Publish(pingEvent{ID: 1})

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic registering after Seal")
		}
	}()
	event.On(d, func(pingEvent) {})
}

func TestConcurrentEmitFlushAndClose(t *testing.T) {
	d := event.NewDispatcher()
	var count atomic.Int64

	event.On(d, func(e pingEvent) {
		count.Add(1)
	})
	d.Seal()

	const workers = 6
	const perWorker = 50
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range perWorker {
				d.Emit(pingEvent{ID: i})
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

	wg.Wait()
	close(stopFlush)
	<-flushDone

	if got := count.Load(); got != workers*perWorker {
		t.Fatalf("expected %d delivered events, got %d", workers*perWorker, got)
	}

	d.Close()
	d.Emit(pingEvent{ID: 999})
	d.Flush()

	if got := count.Load(); got != workers*perWorker {
		t.Fatalf("expected Emit after Close to be ignored, got %d", got)
	}
}
