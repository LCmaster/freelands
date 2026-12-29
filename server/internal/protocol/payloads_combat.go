package protocol

type EntityDiedPayload struct {
	StageID  string `json:"stage_id"`
	EntityID string `json:"entity_id"`
	KillerID string `json:"killer_id,omitempty"`
}

type AttackStartedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
}

type AttackExecutedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
	Damage     int32  `json:"damage"`
}

type AttackStoppedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
}
