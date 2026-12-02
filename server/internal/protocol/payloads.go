package protocol

import (
	"strings"
)

const (
	MaxPlayerNameLength = 32
	MaxChatTextLength   = 256
)

type HandshakeRequestPayload struct {
	ProtocolVersion string `json:"protocol_version"`
	ClientVersion   string `json:"client_version"`
}

func (p *HandshakeRequestPayload) Validate() error {
	if p.ProtocolVersion == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "protocol_version is required."}
	}
	if p.ProtocolVersion != ProtocolVersion {
		return &ProtocolError{Code: ErrUnsupportedVersion, Message: "Unsupported protocol version."}
	}
	if p.ClientVersion == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "client_version is required."}
	}

	return nil
}

type StageLoadedPayload struct {
	StageID string `json:"stage_id"`
}

func (p *StageLoadedPayload) Validate() error {
	id := strings.TrimSpace(p.StageID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "stage_id is required."}
	}
	p.StageID = id
	return nil
}

type HandshakeResponsePayload struct {
	Success         bool   `json:"success"`
	PlayerID        string `json:"player_id"`
	PlayerName      string `json:"player_name"`
	ProtocolVersion string `json:"protocol_version"`
}

type LoadStagePayload struct {
	StageID   string `json:"stage_id"`
	StageName string `json:"stage_name"`
}

type StageSnapshotPayload struct {
	StageID string `json:"stage_id"`
	Tick    uint64 `json:"tick"`
}
