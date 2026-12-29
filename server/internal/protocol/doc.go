// Package protocol defines the shared JSON wire envelope, action constants,
// CSNN error codes, and typed request/response/event payloads mirrored in the
// TypeScript client.
//
// Invariants:
//   - Payload DecodePayload and Validate methods enforce wire shape and numeric
//     finiteness before messages enter game/events.
//   - Any contract change must be mirrored in client/src/lib/protocol/ and
//     docs/NETWORK_PROTOCOL.md (and validated by docs/protocol-fixtures/).
//
// Boundary: zero-dependency wire DTO package — must not import any other
// internal package.
package protocol
