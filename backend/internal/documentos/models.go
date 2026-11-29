package documentos

import (
	"time"

	"github.com/google/uuid"
)

type Input struct {
	Kind      string `json:"kind"`
	ExpiresOn string `json:"expires_on"`
}

type Document struct {
	ID             uuid.UUID `json:"id"`
	VehicleID      uuid.UUID `json:"vehicle_id"`
	Kind           string    `json:"kind"`
	ExpiresOn      string    `json:"expires_on"`
	AttachmentType string    `json:"attachment_type"`
	AttachmentSize int32     `json:"attachment_size"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Alert struct {
	DocumentID    uuid.UUID `json:"document_id"`
	Kind          string    `json:"kind"`
	ExpiresOn     string    `json:"expires_on"`
	ThresholdDays int32     `json:"threshold_days"`
	CreatedAt     time.Time `json:"created_at"`
}

type Attachment struct {
	Type string
	Data []byte
}
