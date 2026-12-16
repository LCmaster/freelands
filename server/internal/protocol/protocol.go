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

type Message struct {
	Type      MessageType     `json:"type"`
	Action    Action          `json:"action"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload"`
}

type Validator interface {
	Validate() error
}

func newMessage(msgType MessageType, action Action, requestID string, payload any) (Message, error) {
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

func NewResponse(action Action, requestID string, payload any) (Message, error) {
	return newMessage(MsgResponse, action, requestID, payload)
}

func NewEvent(action Action, payload any) (Message, error) {
	return newMessage(MsgEvent, action, "", payload)
}

func (m Message) Marshal() ([]byte, error) {
	return json.Marshal(m)
}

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
