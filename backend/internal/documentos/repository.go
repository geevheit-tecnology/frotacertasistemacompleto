package documentos

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	db "github.com/frotacerta/frotacerta/backend/internal/documentos/dbgen"
	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, q: db.New(pool)}
}

func (r *Repository) transaction(ctx context.Context, fn func(*Repository) error) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{pool: r.pool, q: r.q.WithTx(tx)})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ErrNotFound
	}
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" {
		return identity.ErrConflict
	}
	return err
}

func document(row db.ListDocumentsRow) Document {
	return Document{
		ID: row.ID, VehicleID: row.VehicleID, Kind: row.Kind, ExpiresOn: row.ExpiresOn.Time.Format(time.DateOnly),
		AttachmentType: row.AttachmentType, AttachmentSize: row.AttachmentSize, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (r *Repository) list(ctx context.Context, vehicle uuid.UUID) ([]Document, error) {
	rows, err := r.q.ListDocuments(ctx, vehicle)
	items := make([]Document, 0, len(rows))
	for _, row := range rows {
		items = append(items, document(row))
	}
	return items, err
}

func (r *Repository) lock(ctx context.Context, vehicle, id uuid.UUID) (Document, error) {
	row, err := r.q.LockDocument(ctx, db.LockDocumentParams{ID: id, VehicleID: vehicle})
	return document(db.ListDocumentsRow(row)), err
}

func (r *Repository) save(ctx context.Context, vehicle, id uuid.UUID, kind string, expiration time.Time) (Document, error) {
	date := pgtype.Date{Time: expiration, Valid: true}
	if id == uuid.Nil {
		row, err := r.q.CreateDocument(ctx, db.CreateDocumentParams{ID: uuid.New(), VehicleID: vehicle, Kind: kind, ExpiresOn: date})
		return document(db.ListDocumentsRow(row)), err
	}
	row, err := r.q.UpdateDocument(ctx, db.UpdateDocumentParams{ID: id, VehicleID: vehicle, Kind: kind, ExpiresOn: date})
	return document(db.ListDocumentsRow(row)), err
}

func (r *Repository) setAttachment(ctx context.Context, vehicle, id uuid.UUID, file Attachment) (Document, error) {
	row, err := r.q.SetDocumentAttachment(ctx, db.SetDocumentAttachmentParams{
		ID: id, VehicleID: vehicle, AttachmentType: file.Type, AttachmentSize: int32(len(file.Data)), Attachment: file.Data,
	})
	return document(db.ListDocumentsRow(row)), err
}

func (r *Repository) attachment(ctx context.Context, vehicle, id uuid.UUID) (Attachment, error) {
	row, err := r.q.GetDocumentAttachment(ctx, db.GetDocumentAttachmentParams{ID: id, VehicleID: vehicle})
	if errors.Is(err, pgx.ErrNoRows) {
		return Attachment{}, identity.ErrNotFound
	}
	return Attachment{Type: row.AttachmentType, Data: row.Attachment}, err
}

func (r *Repository) record(ctx context.Context, actor uuid.UUID, action string, before *Document, after Document) error {
	var old []byte
	if before != nil {
		var err error
		old, err = json.Marshal(before)
		if err != nil {
			return err
		}
	}
	current, err := json.Marshal(after)
	if err != nil {
		return err
	}
	return r.q.AddDocumentAudit(ctx, db.AddDocumentAuditParams{
		ID: uuid.New(), DocumentID: after.ID, ActorID: actor, Action: action, BeforeData: old, AfterData: current,
	})
}

func (r *Repository) generateAlerts(ctx context.Context, day time.Time) (int64, error) {
	return r.q.GenerateDocumentAlerts(ctx, pgtype.Date{Time: day, Valid: true})
}

func (r *Repository) alerts(ctx context.Context, vehicle uuid.UUID) ([]Alert, error) {
	rows, err := r.q.ListDocumentAlerts(ctx, vehicle)
	items := make([]Alert, 0, len(rows))
	for _, row := range rows {
		items = append(items, Alert{
			DocumentID: row.DocumentID, Kind: row.Kind, ExpiresOn: row.ExpiresOn.Time.Format(time.DateOnly),
			ThresholdDays: row.ThresholdDays, CreatedAt: row.CreatedAt,
		})
	}
	return items, err
}
