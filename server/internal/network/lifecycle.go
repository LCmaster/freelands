package network

import (
	"context"
	"errors"
	"fmt"
	"github.com/LCmaster/freelands/server/internal/logger"
	"net"
	"net/http"
	"time"
)

func (n *Network) Start(ctx context.Context) error {
	n.mu.Lock()
	switch n.state {
	case networkStateStopped:
		n.mu.Unlock()
		return ErrAlreadyStopped
	case networkStateStarting, networkStateStarted:
		n.mu.Unlock()
		return ErrAlreadyStarted
	}
	n.state = networkStateStarting
	listener := n.customListener
	listenFn := n.listen
	n.mu.Unlock()

	if listenFn == nil {
		listenFn = net.Listen
	}

	n.logger.Info(
		"Starting HTTP server",
		logger.String("host", n.host),
		logger.Int("port", n.port),
	)

	if listener == nil {
		var err error
		listener, err = listenFn("tcp", n.httpServer.Addr)
		if err != nil {
			n.mu.Lock()
			if n.state == networkStateStarting {
				n.state = networkStateIdle
			}
			n.mu.Unlock()
			return err
		}
	}

	n.mu.Lock()
	if n.state != networkStateStarting {
		n.mu.Unlock()
		_ = listener.Close()
		return ErrAlreadyStopped
	}
	n.listener = listener
	n.started = true
	n.state = networkStateStarted
	n.mu.Unlock()

	n.readyOnce.Do(func() { close(n.readyCh) })
	n.health.SetStartTime(time.Now())
	return nil
}

func (n *Network) Run(ctx context.Context) error {
	n.mu.Lock()
	started := n.started
	stopped := n.state == networkStateStopped
	listener := n.listener
	n.mu.Unlock()
	if !started {
		return errors.New("network: server not started")
	}
	if stopped || listener == nil {
		return nil
	}

	n.logger.Info("HTTP server listening", logger.String("addr", listener.Addr().String()))
	err := n.httpServer.Serve(listener)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop rejects new HTTP and WebSocket connections, shuts down the HTTP server, waits for
// active HTTP requests and WebSocket handlers (including deferred SessionDisconnected
// publications) to finish, unsubscribes from the bus, and closes the listener.
//
// Returning nil guarantees Network is fully quiescent: no new handlers can be admitted,
// all tracked HTTP and WS handlers have exited, and no further SessionConnected/SessionDisconnected
// events can be published. Returning ErrShutdownIncomplete (wrapping ErrShutdownTimeout only when
// triggered by ctx deadline expiration; explicit context cancellation and other errors wrap
// ErrShutdownIncomplete without ErrShutdownTimeout) means handlers may still be unwinding or
// listener cleanup failed.
func (n *Network) Stop(ctx context.Context) error {
	n.mu.Lock()
	n.state = networkStateStopped
	n.mu.Unlock()

	n.beginHTTPShutdown()
	n.ws.beginShutdown()
	httpErr := n.httpServer.Shutdown(ctx)
	if httpErr != nil {
		_ = n.httpServer.Close()
	}
	wsErr := n.ws.waitQuiescent(ctx)
	httpDrainErr := n.waitHTTPQuiescent(ctx)

	n.mu.Lock()
	unsubs := n.unsubs
	n.unsubs = nil
	listener := n.listener
	n.listener = nil
	n.mu.Unlock()

	for _, unsub := range unsubs {
		unsub()
	}
	n.unsubbed.Store(true)
	var closeErr error
	if listener != nil {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			closeErr = err
		}
	}
	if httpErr == nil && httpDrainErr == nil && closeErr == nil {
		n.httpQuiesced.Store(true)
	}

	if httpErr != nil || wsErr != nil || httpDrainErr != nil || closeErr != nil {
		joined := errors.Join(wsErr, httpErr, httpDrainErr, closeErr)
		timedOut := errors.Is(httpErr, context.DeadlineExceeded) ||
			errors.Is(wsErr, context.DeadlineExceeded) ||
			errors.Is(httpDrainErr, context.DeadlineExceeded)
		if timedOut {
			return fmt.Errorf("%w: %w: %w", ErrShutdownIncomplete, ErrShutdownTimeout, joined)
		}
		return fmt.Errorf("%w: %w", ErrShutdownIncomplete, joined)
	}
	return nil
}

// ShutdownStatus returns a point-in-time snapshot of Network shutdown and quiescence state.
func (n *Network) ShutdownStatus() ShutdownStatus {
	n.httpMu.RLock()
	httpClosed := n.httpClosed
	activeHTTP := n.activeHTTP
	n.httpMu.RUnlock()

	wsActive := n.ws.activeCount()
	nonWSHTTP := activeHTTP - wsActive
	if nonWSHTTP < 0 {
		nonWSHTTP = 0
	}
	httpQuiesced := n.httpQuiesced.Load() && n.isHTTPDrained()
	wsQuiesced := n.ws.isQuiescent()
	unsubbed := n.unsubbed.Load()

	return ShutdownStatus{
		ShuttingDown:       httpClosed,
		Quiescent:          wsQuiesced && httpQuiesced && unsubbed,
		HTTPQuiesced:       httpQuiesced,
		WSQuiesced:         wsQuiesced,
		Unsubscribed:       unsubbed,
		ActiveWSConns:      wsActive,
		ActiveHTTPRequests: nonWSHTTP,
	}
}

// IsQuiescent reports whether Network has rejected new HTTP/WS admissions,
// shut down its HTTP server cleanly, drained all tracked HTTP and WS handlers,
// and detached its bus subscriptions.
func (n *Network) IsQuiescent() bool {
	return n.ShutdownStatus().Quiescent
}

func (n *Network) trackHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.httpMu.Lock()
		if n.httpClosed {
			n.httpMu.Unlock()
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		n.activeHTTP++
		n.httpWG.Add(1)
		n.httpMu.Unlock()

		defer func() {
			n.httpMu.Lock()
			if n.activeHTTP > 0 {
				n.activeHTTP--
			}
			n.httpMu.Unlock()
			n.httpWG.Done()
		}()

		next.ServeHTTP(w, r)
	})
}

func (n *Network) beginHTTPShutdown() {
	n.httpMu.Lock()
	n.httpClosed = true
	n.httpMu.Unlock()

	n.httpQuiesceOnce.Do(func() {
		go func() {
			n.httpWG.Wait()
			close(n.httpQuiescedCh)
		}()
	})
}

func (n *Network) waitHTTPQuiescent(ctx context.Context) error {
	select {
	case <-n.httpQuiescedCh:
		return nil
	default:
	}

	select {
	case <-n.httpQuiescedCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *Network) isHTTPDrained() bool {
	n.httpMu.RLock()
	closed := n.httpClosed
	n.httpMu.RUnlock()
	if !closed {
		return false
	}
	select {
	case <-n.httpQuiescedCh:
		return true
	default:
		return false
	}
}
