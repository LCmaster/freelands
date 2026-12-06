package protocol

import (
	"encoding/json"
	"fmt"
)

type ErrorCode uint32

// Error codes follow a 4-digit CSNN layout:
//
//	C  = Category (1=Protocol, 2=Session, 3=Stage, 4=Gameplay, 5=Server)
//	S  = Subsystem within the category (0=general)
//	NN = Specific error (00=generic fallback, 01-99=specific error)
const (
	// 1xxx Protocol / Wire
	ErrProtocol           ErrorCode = 1000
	ErrInvalidMessage     ErrorCode = 1001
	ErrInvalidPayload     ErrorCode = 1002
	ErrUnsupportedVersion ErrorCode = 1101
	ErrUnknownAction      ErrorCode = 1201
	ErrRateLimited        ErrorCode = 1301

	// 2xxx Session / Auth
	ErrSession           ErrorCode = 2000
	ErrHandshakeRequired ErrorCode = 2001
	ErrAlreadyHandshaked ErrorCode = 2002
	ErrUnauthorized      ErrorCode = 2003
	ErrAuthTimeout       ErrorCode = 2004

	// 3xxx Stage / World
	ErrStage             ErrorCode = 3000
	ErrInvalidStageState ErrorCode = 3001
	ErrStageNotFound     ErrorCode = 3002
	ErrEntityNotFound    ErrorCode = 3101

	// 4xxx Gameplay / Actions
	ErrGameplay        ErrorCode = 4000
	ErrCannotMove      ErrorCode = 4101
	ErrNotInteractable ErrorCode = 4201
	ErrOutOfRange      ErrorCode = 4202

	// 5xxx Server / Internal
	ErrInternal   ErrorCode = 5000
	ErrServerBusy ErrorCode = 5001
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
