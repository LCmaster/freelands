// Package config loads and validates server configuration from defaults, .env
// files, environment variables, and CLI flags.
//
// Invariants:
//   - Precedence order is defaults < .env < environment variables < CLI flags.
//   - Validation rejects unsafe production settings (for example, wildcard CORS
//     or the in-memory database driver when APP_ENV=production).
//
// Boundary: imported exclusively by cmd/server/main.go; internal modules accept
// their own plain Options structs instead.
package config
