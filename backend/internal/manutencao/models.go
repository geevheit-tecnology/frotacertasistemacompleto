package manutencao

import (
	"time"

	"github.com/google/uuid"
)

type PlanInput struct {
	Name         string `json:"name"`
	IntervalKM   int32  `json:"interval_km"`
	IntervalDays int32  `json:"interval_days"`
	BaselineKM   *int32 `json:"baseline_km"`
	BaselineOn   string `json:"baseline_on"`
	Active       *bool  `json:"active"`
}

type Plan struct {
	ID           uuid.UUID `json:"id"`
	VehicleID    uuid.UUID `json:"vehicle_id"`
	Name         string    `json:"name"`
	IntervalKM   int32     `json:"interval_km"`
	IntervalDays int32     `json:"interval_days"`
	BaselineKM   int32     `json:"baseline_km"`
	BaselineOn   string    `json:"baseline_on"`
	Active       bool      `json:"active"`
}

type OdometerInput struct {
	KM *int32 `json:"km"`
}

type Odometer struct {
	KM int32 `json:"km"`
}

type OrderInput struct {
	Description string `json:"description"`
}

type CloseInput struct {
	OdometerKM *int32 `json:"odometer_km"`
}

type ItemInput struct {
	Kind          string `json:"kind"`
	Description   string `json:"description"`
	Quantity      int32  `json:"quantity"`
	UnitCostCents *int64 `json:"unit_cost_cents"`
}

type Item struct {
	ID            uuid.UUID `json:"id"`
	Kind          string    `json:"kind"`
	Description   string    `json:"description"`
	Quantity      int32     `json:"quantity"`
	UnitCostCents int64     `json:"unit_cost_cents"`
}

type Order struct {
	ID             uuid.UUID  `json:"id"`
	VehicleID      uuid.UUID  `json:"vehicle_id"`
	PlanID         *uuid.UUID `json:"plan_id"`
	Description    string     `json:"description"`
	Status         string     `json:"status"`
	DueReason      string     `json:"due_reason"`
	OpenedAt       time.Time  `json:"opened_at"`
	ClosedAt       *time.Time `json:"closed_at"`
	ClosedKM       *int32     `json:"closed_km"`
	Items          []Item     `json:"items"`
	TotalCostCents int64      `json:"total_cost_cents"`
}
