package protocol

import "strings"

type MerchantBuyPayload struct {
	TargetID string `json:"target_id"`
	ItemID   string `json:"item_id"`
	Quantity *int32 `json:"quantity"`
}

func (p *MerchantBuyPayload) Validate() error {
	p.TargetID = strings.TrimSpace(p.TargetID)
	p.ItemID = strings.TrimSpace(p.ItemID)
	if p.TargetID == "" || p.ItemID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id and item_id are required."}
	}
	if p.Quantity == nil || *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	return nil
}

type MerchantSellPayload struct {
	TargetID string `json:"target_id"`
	Slot     *int   `json:"slot"`
	Quantity *int32 `json:"quantity"`
}

func (p *MerchantSellPayload) Validate() error {
	p.TargetID = strings.TrimSpace(p.TargetID)
	if p.TargetID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id is required."}
	}
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	if p.Quantity == nil || *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	return nil
}

type MerchantOfferSnapshot struct {
	Item  ItemSummarySnapshot `json:"item"`
	Price int64               `json:"price"`
	Stock int32               `json:"stock"`
}

type MerchantResponsePayload struct {
	TargetID string                  `json:"target_id"`
	Name     string                  `json:"name"`
	Greeting string                  `json:"greeting,omitempty"`
	Offers   []MerchantOfferSnapshot `json:"offers"`
}
