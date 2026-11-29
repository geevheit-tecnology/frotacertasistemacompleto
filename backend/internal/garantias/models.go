package garantias

import (
	"time"

	"github.com/google/uuid"
)

type Input struct {
	OrderID   uuid.UUID `json:"order_id"`
	ItemID    uuid.UUID `json:"item_id"`
	Supplier  string    `json:"supplier"`
	Invoice   string    `json:"invoice"`
	ExpiresOn *string   `json:"expires_on"`
	ExpiresKM *int32    `json:"expires_km"`
}

type Warranty struct {
	Input
	ID              uuid.UUID `json:"id"`
	VehicleID       uuid.UUID `json:"vehicle_id"`
	ItemKind        string    `json:"item_kind"`
	ItemDescription string    `json:"item_description"`
	StartsOn        string    `json:"starts_on"`
	StartsKM        int32     `json:"starts_km"`
}

type FailureInput struct {
	RequestID   uuid.UUID `json:"request_id"`
	OccurredOn  string    `json:"occurred_on"`
	OdometerKM  *int32    `json:"odometer_km"`
	Description string    `json:"description"`
}

type Failure struct {
	ID          uuid.UUID  `json:"id"`
	WarrantyID  uuid.UUID  `json:"warranty_id"`
	OccurredOn  string     `json:"occurred_on"`
	OdometerKM  int32      `json:"odometer_km"`
	Description string     `json:"description"`
	Covered     bool       `json:"covered"`
	ClaimID     *uuid.UUID `json:"claim_id"`
}

type ClaimInput struct {
	Status string `json:"status"`
	Notes  string `json:"notes"`
}

type Claim struct {
	ID         uuid.UUID `json:"id"`
	WarrantyID uuid.UUID `json:"warranty_id"`
	FailureID  uuid.UUID `json:"failure_id"`
	Supplier   string    `json:"supplier"`
	Invoice    string    `json:"invoice"`
	Status     string    `json:"status"`
	Notes      string    `json:"notes"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
