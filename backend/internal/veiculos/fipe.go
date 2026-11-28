package veiculos

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/frotacerta/frotacerta/backend/internal/identity"
	"github.com/google/uuid"
)

type FipeReference struct {
	Code     string `json:"code"`
	Category string `json:"category"`
	YearID   string `json:"year_id"`
}

type FipeYear struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type FipeQuote struct {
	AmountCents    int64     `json:"amount_cents"`
	ReferenceMonth string    `json:"reference_month"`
	CheckedAt      time.Time `json:"checked_at"`
	Source         string    `json:"source"`
}

type VehicleFipe struct {
	Reference *FipeReference `json:"reference,omitempty"`
	Quote     *FipeQuote     `json:"quote,omitempty"`
}

type ProviderQuote struct {
	AmountCents     int64
	ReferenceMonth  string
	ReferencePeriod int32
}

type ValuationProvider interface {
	Years(context.Context, string, string) ([]FipeYear, error)
	Quote(context.Context, FipeReference) (ProviderQuote, error)
}

var (
	ErrFipeUnavailable = &identity.Fault{Status: http.StatusServiceUnavailable, Code: "fipe_unavailable", Message: "Consulta FIPE indisponível. Tente novamente mais tarde."}
	ErrFipeLimit       = errors.New("limite do provedor FIPE atingido")
	fipeCodePattern    = regexp.MustCompile(`^[0-9]{6}-[0-9]$`)
	fipeYearPattern    = regexp.MustCompile(`^([0-9]{4}|32000)-[0-9]$`)
)

func fipeReference(category, code, yearID string) *FipeReference {
	if code == "" {
		return nil
	}
	return &FipeReference{Category: category, Code: code, YearID: yearID}
}

func normalizeFipe(ref *FipeReference) bool {
	ref.Category = strings.ToLower(strings.TrimSpace(ref.Category))
	ref.Code = strings.TrimSpace(ref.Code)
	ref.YearID = strings.TrimSpace(ref.YearID)
	return validFipeKey(ref.Category, ref.Code) && fipeYearPattern.MatchString(ref.YearID)
}

func validFipeKey(category, code string) bool {
	return (category == "cars" || category == "motorcycles" || category == "trucks") && fipeCodePattern.MatchString(code)
}

func (s *Service) FipeYears(ctx context.Context, actor identity.User, category, code string) ([]FipeYear, error) {
	if !identity.HasPermission(actor, "fleet.manage") {
		return nil, identity.ErrForbidden
	}
	if !validFipeKey(category, code) {
		return nil, identity.ErrValidation
	}
	if s.provider == nil {
		return nil, ErrFipeUnavailable
	}
	years, err := s.provider.Years(ctx, category, code)
	if err != nil && !errors.Is(err, identity.ErrNotFound) {
		return nil, ErrFipeUnavailable
	}
	return years, err
}

func (s *Service) Fipe(ctx context.Context, actor identity.User, id uuid.UUID) (VehicleFipe, error) {
	vehicle, err := s.Get(ctx, actor, id)
	if err != nil || vehicle.Fipe == nil {
		return VehicleFipe{}, err
	}
	return s.repo.fipe(ctx, vehicle.Fipe)
}

func (s *Service) ClearFipe(ctx context.Context, actor identity.User, id uuid.UUID) error {
	if !identity.HasPermission(actor, "fleet.manage") {
		return identity.ErrForbidden
	}
	_, err := s.change(ctx, actor, id, "UPDATED", "", func(vehicle *Vehicle) {
		vehicle.Fipe = nil
	})
	return err
}

// RefreshFipe refreshes distinct references once per day until their current monthly quote is available.
func (s *Service) RefreshFipe(ctx context.Context, now time.Time) error {
	if s.provider == nil {
		return ErrFipeUnavailable
	}
	const dailyLimit = 100
	now = now.UTC()
	day := now.Truncate(24 * time.Hour)
	period := int32(now.Year()*100 + int(now.Month()))
	attempts, err := s.repo.fipeAttempts(ctx, day)
	if err != nil || attempts >= dailyLimit {
		return err
	}
	pending, err := s.repo.fipePending(ctx, day, period, int32(dailyLimit-attempts))
	if err != nil {
		return err
	}
	var lookupFailed bool
	for _, ref := range pending {
		claimed, err := s.repo.claimFipe(ctx, ref, day)
		if err != nil {
			return err
		}
		if claimed == 0 {
			continue
		}
		quote, err := s.provider.Quote(ctx, ref)
		if errors.Is(err, ErrFipeLimit) {
			return err
		}
		if err != nil {
			lookupFailed = true
			continue
		}
		if err := s.repo.saveFipe(ctx, ref, quote); err != nil {
			return err
		}
	}
	if lookupFailed {
		return ErrFipeUnavailable
	}
	return nil
}
