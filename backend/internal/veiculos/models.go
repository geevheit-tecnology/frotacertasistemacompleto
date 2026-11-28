package veiculos

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Input struct {
	Plate      string         `json:"plate"`
	Renavam    string         `json:"renavam"`
	Chassis    string         `json:"chassis"`
	Prefix     string         `json:"prefix"`
	Brand      string         `json:"brand"`
	Model      string         `json:"model"`
	Year       int32          `json:"year"`
	Type       string         `json:"type"`
	BranchID   uuid.UUID      `json:"branch_id"`
	CostCenter string         `json:"cost_center"`
	Fipe       *FipeReference `json:"fipe,omitempty"`
}

type Vehicle struct {
	Input
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type Event struct {
	ID        uuid.UUID       `json:"id"`
	ActorID   uuid.UUID       `json:"actor_id"`
	Action    string          `json:"action"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	Reason    string          `json:"reason"`
	CreatedAt time.Time       `json:"created_at"`
}
