package events_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/LCmaster/freelands/server/internal/events"
)

type pingEvent struct {
	value int
}

type pongEvent struct {
	value int
}

func TestBusFanOutUnsubscribeReentrantAndClose(t *testing.T) {
	bus := events.NewBus()

	var sum1, sum2, pongs int
	unsub1 := events.On(bus, func(e pingEvent) {
		sum1 += e.value
		bus.Publish(pongEvent{value: e.value * 2})
	})
	unsub2 := events.On(bus, func(e pingEvent) {
		sum2 += e.value
	})
	events.On(bus, func(e pongEvent) {
		pongs += e.value
	})

	bus.Publish(pingEvent{value: 5})
	if sum1 != 5 || sum2 != 5 || pongs != 10 {
		t.Fatalf("unexpected fan-out sums: sum1=%d sum2=%d pongs=%d", sum1, sum2, pongs)
	}

	// Unsubscribe is idempotent and stops delivery for sub1 only.
	unsub1()
	unsub1()
	bus.Publish(pingEvent{value: 3})
	if sum1 != 5 || sum2 != 8 || pongs != 10 {
		t.Fatalf("unexpected post-unsubscribe sums: sum1=%d sum2=%d pongs=%d", sum1, sum2, pongs)
	}
	unsub2()

	// Unsubscribing inside a handler does not deadlock or panic.
	var selfCalls int
	var unsubSelf func()
	unsubSelf = events.On(bus, func(e pingEvent) {
		selfCalls++
		unsubSelf()
	})
	bus.Publish(pingEvent{value: 1})
	bus.Publish(pingEvent{value: 1})
	if selfCalls != 1 {
		t.Fatalf("expected 1 self-unsubscribed call, got %d", selfCalls)
	}

	bus.Close()
	bus.Publish(pingEvent{value: 99})
	if got := events.On(bus, func(pingEvent) { t.Fatal("should not run after Close") }); got == nil {
		t.Fatal("expected non-nil unsubscribe func after Close")
	}
}

func TestBusConcurrency(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	var count atomic.Int64
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				unsub := events.On(bus, func(e pingEvent) {
					count.Add(int64(e.value))
				})
				bus.Publish(pingEvent{value: 1})
				if i%2 == 0 {
					unsub()
				}
			}
		}()
	}
	wg.Wait()
	if count.Load() == 0 {
		t.Fatal("expected concurrent deliveries > 0")
	}
}
