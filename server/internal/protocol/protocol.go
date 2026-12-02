package protocol

import (
	"encoding/json"
	"fmt"
)

const ProtocolVersion = "1.0"
const MaxMessageSize = 4 * 1024

type MessageType string

const (
	MsgRequest  = "request"
	MsgResponse = "response"
	MsgEvent    = "event"
)

type Message struct {
	Type      MessageType     `json:"type"`
	Action    string          `json:"action"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

type ErrorCode uint32

const (
	ErrInvalidPayload     = 100
	ErrUnsupportedVersion = 101
)

type ProtocolError struct {
	Code    ErrorCode
	Message string
}

func (e *ProtocolError) Error() string {
	return fmt.Sprintf("protocol error %d: %s", e.Code, e.Message)
}
