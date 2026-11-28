package veiculos

import (
	"testing"

	"github.com/google/uuid"
)

func validInput(branch uuid.UUID) Input {
	return Input{Plate: "abc-1d23", Renavam: "01234567890", Chassis: "9bwzzzc1zyp000001",
		Prefix: "F-01", Brand: "Marca", Model: "Modelo", Year: 2025, Type: "Caminhão",
		BranchID: branch, CostCenter: "Operações"}
}

func TestNormalizeInput(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Input)
		want bool
	}{
		{"Mercosul", func(*Input) {}, true},
		{"placa antiga", func(v *Input) { v.Plate = " DEF-1234 " }, true},
		{"separador inválido", func(v *Input) { v.Plate = "A-BC1234" }, false},
		{"renavam curto", func(v *Input) { v.Renavam = "123" }, false},
		{"chassi com I", func(v *Input) { v.Chassis = "9BWZZZCIZYP000001" }, false},
		{"ano ausente", func(v *Input) { v.Year = 0 }, false},
		{"filial ausente", func(v *Input) { v.BranchID = uuid.Nil }, false},
		{"centro vazio", func(v *Input) { v.CostCenter = "  " }, false},
		{"marca com byte nulo", func(v *Input) { v.Brand = "abc\x00" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validInput(uuid.New())
			tt.edit(&input)
			if got := normalizeInput(&input); got != tt.want {
				t.Fatalf("normalizeInput = %v, esperado %v", got, tt.want)
			}
			if tt.name == "Mercosul" && (input.Plate != "ABC1D23" || input.Chassis != "9BWZZZC1ZYP000001") {
				t.Fatalf("normalização incorreta: %+v", input)
			}
		})
	}
}

func TestValidStatus(t *testing.T) {
	for _, status := range []string{initialStatus, "EM_IMPLANTACAO", "ATIVO", "EM_MANUTENCAO", "BLOQUEADO", "RESERVA", "EM_VENDA", "BAIXADO"} {
		if !validStatus(status) {
			t.Errorf("status rejeitado: %s", status)
		}
	}
	if validStatus("INDEFINIDO") || validStatus("") {
		t.Fatal("status fora do ciclo aceito")
	}
}
