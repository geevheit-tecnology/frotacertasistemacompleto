package documentos

import (
	"context"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
	"github.com/google/uuid"
)

const MaxAttachmentSize = 2 * 1024 * 1024

var (
	errInvalidDocument   = &identity.Fault{Status: 422, Code: "invalid_document", Message: "Confira o tipo e a data de vencimento do documento."}
	errInvalidAttachment = &identity.Fault{Status: 415, Code: "invalid_attachment", Message: "O anexo deve ser um PDF, JPEG ou PNG válido."}
	errLargeAttachment   = &identity.Fault{Status: 413, Code: "attachment_too_large", Message: "O tamanho máximo do anexo é 2 MiB."}
)

type VehicleDirectory interface {
	Get(context.Context, identity.User, uuid.UUID) (veiculos.Vehicle, error)
}

type Service struct {
	repo     *Repository
	vehicles VehicleDirectory
}

func NewService(repo *Repository, vehicles VehicleDirectory) *Service {
	return &Service{repo: repo, vehicles: vehicles}
}

func (s *Service) authorize(ctx context.Context, actor identity.User, vehicle uuid.UUID) error {
	if !identity.HasPermission(actor, "documents.manage") {
		return identity.ErrForbidden
	}
	_, err := s.vehicles.Get(ctx, actor, vehicle)
	return err
}

func (s *Service) List(ctx context.Context, actor identity.User, vehicle uuid.UUID) ([]Document, error) {
	if err := s.authorize(ctx, actor, vehicle); err != nil {
		return nil, err
	}
	return s.repo.list(ctx, vehicle)
}

func (s *Service) Save(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, input Input) (Document, error) {
	if err := s.authorize(ctx, actor, vehicle); err != nil {
		return Document{}, err
	}
	expiration, err := time.Parse(time.DateOnly, input.ExpiresOn)
	if err != nil || expiration.Year() < 1900 || !validKind(input.Kind) {
		return Document{}, errInvalidDocument
	}
	var out Document
	err = s.repo.transaction(ctx, func(repo *Repository) error {
		var before *Document
		action := "CREATED"
		if id != uuid.Nil {
			current, err := repo.lock(ctx, vehicle, id)
			if err != nil {
				return err
			}
			if current.Kind != input.Kind {
				return errInvalidDocument
			}
			if current.ExpiresOn == input.ExpiresOn {
				out = current
				return nil
			}
			before, action = &current, "UPDATED"
		}
		saved, err := repo.save(ctx, vehicle, id, input.Kind, expiration)
		if err != nil {
			return err
		}
		if err := repo.record(ctx, actor.ID, action, before, saved); err != nil {
			return err
		}
		out = saved
		return nil
	})
	return out, err
}

func (s *Service) Upload(ctx context.Context, actor identity.User, vehicle, id uuid.UUID, file Attachment) (Document, error) {
	if err := s.authorize(ctx, actor, vehicle); err != nil {
		return Document{}, err
	}
	if err := validateAttachment(file); err != nil {
		return Document{}, err
	}
	var out Document
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		before, err := repo.lock(ctx, vehicle, id)
		if err != nil {
			return err
		}
		saved, err := repo.setAttachment(ctx, vehicle, id, file)
		if err != nil {
			return err
		}
		if err := repo.record(ctx, actor.ID, "ATTACHMENT_SET", &before, saved); err != nil {
			return err
		}
		out = saved
		return nil
	})
	return out, err
}

func (s *Service) Download(ctx context.Context, actor identity.User, vehicle, id uuid.UUID) (Attachment, error) {
	if err := s.authorize(ctx, actor, vehicle); err != nil {
		return Attachment{}, err
	}
	return s.repo.attachment(ctx, vehicle, id)
}

func (s *Service) Alerts(ctx context.Context, actor identity.User, vehicle uuid.UUID) ([]Alert, error) {
	if err := s.authorize(ctx, actor, vehicle); err != nil {
		return nil, err
	}
	return s.repo.alerts(ctx, vehicle)
}

func (s *Service) RefreshAlerts(ctx context.Context, now time.Time) error {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return err
	}
	local := now.In(location)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	_, err = s.repo.generateAlerts(ctx, day)
	return err
}

func validKind(kind string) bool {
	switch kind {
	case "CRLV", "SEGURO", "RNTRC", "IPVA", "LICENCIAMENTO", "TACOGRAFO":
		return true
	default:
		return false
	}
}

func validateAttachment(file Attachment) error {
	if len(file.Data) > MaxAttachmentSize {
		return errLargeAttachment
	}
	switch file.Type {
	case "application/pdf", "image/jpeg", "image/png":
		if http.DetectContentType(file.Data) == file.Type {
			return nil
		}
	}
	return errInvalidAttachment
}
