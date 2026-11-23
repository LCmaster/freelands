package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/LCmaster/freelands/server/internal/server"
	"github.com/caarlos0/env/v11"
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
	err := env.Parse(&serverConfig)
	if err != nil {
		log.Fatalf("Failed to parse environment variables: %v", err)
	}

	//TODO: Parse command line arguments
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
	fmt.Printf("Server is running on http://%s", serverAddr)
	if err := http.ListenAndServe(serverAddr, handler); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
