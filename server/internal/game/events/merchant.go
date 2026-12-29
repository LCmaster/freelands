package events

import "github.com/google/uuid"

type MerchantOpenRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type MerchantBuyRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
	ItemID        string
	Quantity      int32
}

type MerchantSellRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
	Slot          int
	Quantity      int32
}

type MerchantAction uint8

const (
	MerchantActionOpen MerchantAction = iota + 1
	MerchantActionBuy
)

func (a MerchantAction) String() string {
	switch a {
	case MerchantActionOpen:
		return "merchant.open"
	case MerchantActionBuy:
		return "merchant.buy"
	default:
		return "unknown"
	}
}

type MerchantOfferView struct {
	Item  ItemSummaryView
	Price int64
	Stock int32
}

type MerchantResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Action        MerchantAction
	TargetID      uuid.UUID
	Name          string
	Greeting      string
	Offers        []MerchantOfferView
}
