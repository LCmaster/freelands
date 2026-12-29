package protocol

import "strings"

type DialogueChooseRequestPayload struct {
	SessionID  string `json:"session_id"`
	NPCID      string `json:"npc_id"`
	NodeID     string `json:"node_id"`
	ResponseID string `json:"response_id"`
}

func (p *DialogueChooseRequestPayload) Validate() error {
	p.SessionID = strings.TrimSpace(p.SessionID)
	p.NPCID = strings.TrimSpace(p.NPCID)
	p.NodeID = strings.TrimSpace(p.NodeID)
	p.ResponseID = strings.TrimSpace(p.ResponseID)
	if p.SessionID == "" || p.NPCID == "" || p.NodeID == "" || p.ResponseID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "session_id, npc_id, node_id, and response_id are required."}
	}
	return nil
}

type DialogueCloseRequestPayload struct {
	SessionID string `json:"session_id"`
}

func (p *DialogueCloseRequestPayload) Validate() error {
	p.SessionID = strings.TrimSpace(p.SessionID)
	if p.SessionID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "session_id is required."}
	}
	return nil
}

type DialogueResponseOptionSnapshot struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type DialogueStatePayload struct {
	SessionID  string                           `json:"session_id"`
	NPCID      string                           `json:"npc_id"`
	NPCName    string                           `json:"npc_name"`
	NodeID     string                           `json:"node_id"`
	Text       string                           `json:"text"`
	Responses  []DialogueResponseOptionSnapshot `json:"responses"`
	IsTerminal bool                             `json:"is_terminal"`
}

type DialogueEndedPayload struct {
	SessionID string `json:"session_id"`
	Reason    string `json:"reason"`
}
