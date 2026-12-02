package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const ProtocolVersion = "1.0"
const MaxMessageSize = 4 * 1024

type MessageType string

const (
	MsgRequest  MessageType = "request"
	MsgResponse MessageType = "response"
	MsgEvent    MessageType = "event"
)

const (
	ActionHandshake       = "handshake"
	ActionLoadStage       = "load_stage"
	ActionStageLoaded     = "stage_loaded"
	ActionStageSnapshot   = "stage_snapshot"
	ActionMove            = "move"
	ActionChat            = "chat"
	ActionPlayerJoined    = "player_joined"
	ActionPlayerLeft      = "player_left"
	ActionServerBroadcast = "server_broadcast"
	ActionError           = "error"
)

type Message struct {
	Type      MessageType     `json:"type"`
	Action    string          `json:"action"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

type ErrorCode uint32

const (
	ErrInvalidPayload     ErrorCode = 100
	ErrUnsupportedVersion ErrorCode = 101
	ErrInvalidMessage     ErrorCode = 102
	ErrUnknownAction      ErrorCode = 103
	ErrHandshakeRequired  ErrorCode = 104
	ErrInvalidStageState  ErrorCode = 105
)

type ProtocolError struct {
	Code    ErrorCode
	Message string
}

func (e *ProtocolError) Error() string {
	return fmt.Sprintf("protocol error %d: %s", e.Code, e.Message)
}

func (e *ProtocolError) ToMessage(requestID string) Message {
	return NewError(requestID, e.Code, e.Message)
}

// Validator can be implemented by inbound payloads so DecodePayload validates
// them automatically.
type Validator interface {
	Validate() error
}

func newMessage(msgType MessageType, action, requestID string, payload any) (Message, error) {
	var raw json.RawMessage
	if payload == nil {
		raw = json.RawMessage("{}")
	} else {
		b, err := json.Marshal(payload)
		if err != nil {
			return Message{}, fmt.Errorf("marshal %s payload: %w", action, err)
		}
		raw = b
	}
	return Message{
		Type:      msgType,
		Action:    action,
		RequestID: requestID,
		Payload:   raw,
	}, nil
}

func NewRequest(action, requestID string, payload any) (Message, error) {
	return newMessage(MsgRequest, action, requestID, payload)
}

func NewResponse(action, requestID string, payload any) (Message, error) {
	return newMessage(MsgResponse, action, requestID, payload)
}

func NewEvent(action string, payload any) (Message, error) {
	return newMessage(MsgEvent, action, "", payload)
}

func NewError(requestID string, code ErrorCode, text string) Message {
	raw, _ := json.Marshal(ErrorPayload{Code: code, Message: text})
	msgType := MsgEvent
	if requestID != "" {
		msgType = MsgResponse
	}
	return Message{
		Type:      msgType,
		Action:    ActionError,
		RequestID: requestID,
		Payload:   raw,
	}
}

func (m Message) Marshal() ([]byte, error) {
	return json.Marshal(m)
}

// Decode parses and validates the top-level message envelope.
func Decode(data []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		return Message{}, &ProtocolError{Code: ErrInvalidMessage, Message: "Message could not be parsed."}
	}
	switch m.Type {
	case MsgRequest, MsgResponse, MsgEvent:
	default:
		return Message{}, &ProtocolError{Code: ErrInvalidMessage, Message: "Invalid or missing message type."}
	}
	if m.Action == "" {
		return Message{}, &ProtocolError{Code: ErrInvalidMessage, Message: "Message action is required."}
	}
	return m, nil
}

// DecodePayload unmarshals m.Payload into T and invokes Validate() when T
// implements Validator.
func DecodePayload[T any](m Message) (T, error) {
	var v T
	payload := bytes.TrimSpace(m.Payload)
	if len(payload) == 0 || bytes.Equal(payload, []byte("null")) {
		return v, &ProtocolError{Code: ErrInvalidPayload, Message: "Payload is required."}
	}
	if payload[0] != '{' {
		return v, &ProtocolError{Code: ErrInvalidPayload, Message: "Payload must be a JSON object."}
	}
	if err := json.Unmarshal(payload, &v); err != nil {
		return v, &ProtocolError{Code: ErrInvalidPayload, Message: "Payload does not match the specification."}
	}
	if validator, ok := any(&v).(Validator); ok {
		if err := validator.Validate(); err != nil {
			return v, err
		}
	}
	return v, nil
}
