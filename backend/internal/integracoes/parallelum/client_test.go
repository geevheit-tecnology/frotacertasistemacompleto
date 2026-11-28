package parallelum

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/frotacerta/frotacerta/backend/internal/veiculos"
)

func TestQuote(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		wantError bool
	}{
		{"cotação válida", 200, `{"codeFipe":"014090-2","price":"R$ 119.329,42","referenceMonth":"março de 2026"}`, false},
		{"limite", 429, `{}`, true},
		{"modelo incorreto", 200, `{"codeFipe":"000000-0","price":"R$ 119.329,42","referenceMonth":"março de 2026"}`, true},
		{"preço inválido", 200, `{"codeFipe":"014090-2","price":"R$ 119.3,42","referenceMonth":"março de 2026"}`, true},
		{"mês inválido", 200, `{"codeFipe":"014090-2","price":"R$ 119.329,42","referenceMonth":"indisponível"}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/trucks/014090-2/years/2020-3" || r.Header.Get("X-Subscription-Token") != "test-token" {
					t.Errorf("consulta inesperada: %s", r.URL.Path)
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			client := New("test-token")
			client.baseURL = server.URL
			got, err := client.Quote(context.Background(), veiculos.FipeReference{Code: "014090-2", Category: "trucks", YearID: "2020-3"})
			if (err != nil) != tt.wantError {
				t.Fatalf("erro inesperado: %v", err)
			}
			if tt.status == 429 && !errors.Is(err, veiculos.ErrFipeLimit) {
				t.Fatalf("limite não sinalizado: %v", err)
			}
			if err == nil && (got.AmountCents != 11932942 || got.ReferencePeriod != 202603) {
				t.Fatalf("cotação incorreta: %+v", got)
			}
		})
	}
}
