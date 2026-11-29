package manutencao

import (
	"testing"
	"time"
)

func TestDueReason(t *testing.T) {
	plan := Plan{BaselineOn: "2026-11-01", BaselineKM: 1000, IntervalDays: 10, IntervalKM: 500}
	tests := []struct {
		name    string
		date    string
		km      int32
		reading bool
		want    string
	}{
		{"nenhum", "2026-11-10", 1499, true, ""},
		{"km antes da data", "2026-11-10", 1500, true, "KM"},
		{"data sem leitura", "2026-11-11", 0, false, "DATE"},
		{"dois limites", "2026-11-11", 1500, true, "BOTH"},
		{"km sem leitura não vence", "2026-11-10", 1500, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			today, err := time.Parse(time.DateOnly, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			got, err := dueReason(plan, tc.km, tc.reading, today)
			if err != nil || got != tc.want {
				t.Fatalf("motivo %q, esperado %q, erro %v", got, tc.want, err)
			}
		})
	}
}
