package ledger

import "testing"

func TestCodigoEmbarquePreservaFormatoDasReservasAntigas(t *testing.T) {
	chaves := ParDeChaves{Privada: "chave-teste"}
	antigo := CodigoEmbarque(chaves, "esc-antigo", "empresa-a", "CAR-001")
	if antigo != "X33QS7IBK4W52OKP" {
		t.Fatalf("código antigo alterado: %q", antigo)
	}

	escrowID, err := NovoIDEscrow()
	if err != nil {
		t.Fatal(err)
	}
	novo := CodigoEmbarque(chaves, escrowID, "empresa-a", "CAR-001")
	if len(novo) != 8 {
		t.Fatalf("novo código deveria ter 8 caracteres: %q", novo)
	}
	if recuperado := CodigoEmbarque(chaves, escrowID, "empresa-a", "CAR-001"); recuperado != novo {
		t.Fatal("código novo mudou ao ser recuperado")
	}
}
