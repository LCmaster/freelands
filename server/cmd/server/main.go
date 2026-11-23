package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LCmaster/freelands/server/internal/server"
	"github.com/alexflint/go-arg"
	"github.com/joho/godotenv"
)

type HealthResponse struct {
	Status        string  `json:"status"`
	UptimeSeconds float64 `json:"uptimeSeconds"`
}

func main() {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("server/.env")

	var serverConfig server.ServerConfig
	arg.MustParse(&serverConfig)

	//TODO: Initialize logger
	//TODO: Initialize database
	fmt.Println("====> Starting HTTP server <====")
	startTime := time.Now()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		uptime := time.Since(startTime).Seconds()
		res := HealthResponse{
			Status:        "ok",
			UptimeSeconds: uptime,
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})

	handler := server.CorsMiddleware(serverConfig.AllowedOrigins, mux)
	serverAddr := fmt.Sprintf("%s:%d", serverConfig.Host, serverConfig.Port)
	httpServer := &http.Server{
		Addr:    serverAddr,
		Handler: handler,
	}

	go func() {
		fmt.Printf("Server is running on http://%s", serverAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()

	fmt.Println("\nShutdown signal received...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverConfig.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	fmt.Println("Server stopped!")
}
