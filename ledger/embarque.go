package ledger

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"strings"
)

const prefixoEscrowCodigoCurto = "esc-v2"

func NovoIDEscrow() (string, error) {
	return NovoID(prefixoEscrowCodigoCurto)
}

// CodigoEmbarque é derivado no terminal do passageiro, que guarda a chave.
// O mesmo código pode ser recuperado após fechar e reabrir o terminal.
func CodigoEmbarque(chaves ParDeChaves, escrowID, empresaID, caronaID string) string {
	contexto, _ := json.Marshal([]string{"vaijunto/embarque/v1", escrowID, empresaID, caronaID})
	mac := hmac.New(sha256.New, []byte(chaves.Privada))
	mac.Write(contexto)
	tamanho := 10
	if strings.HasPrefix(escrowID, prefixoEscrowCodigoCurto+"-") {
		tamanho = 5
	}
	return base32.StdEncoding.EncodeToString(mac.Sum(nil)[:tamanho])
}

// HashCodigoEmbarque retorna o hash SHA256 do código de embarque, usado para validar a viagem no momento do embarque.
func HashCodigoEmbarque(codigo string) string {
	hash := sha256.Sum256([]byte(codigo))
	return hex.EncodeToString(hash[:])
}

func HashEmbarqueValido(hash string) bool {
	bytes, err := hex.DecodeString(hash)
	return err == nil && len(bytes) == sha256.Size && strings.ToLower(hash) == hash
}
