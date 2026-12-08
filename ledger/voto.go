package ledger

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
)

func AssinarVoto(hash string, chaves ParDeChaves) (string, error) {
	privada, err := base64.StdEncoding.DecodeString(chaves.Privada)
	if err != nil || len(privada) != ed25519.PrivateKeySize {
		return "", errors.New("chave privada do nó inválida")
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(privada), mensagemVoto(hash))), nil
}

func VerificarVoto(hash, assinatura, chave string) bool {
	publica, err := base64.StdEncoding.DecodeString(chave)
	if err != nil || len(publica) != ed25519.PublicKeySize {
		return false
	}
	voto, err := base64.StdEncoding.DecodeString(assinatura)
	return err == nil && len(voto) == ed25519.SignatureSize && ed25519.Verify(ed25519.PublicKey(publica), mensagemVoto(hash), voto)
}

func VerificarCertificado(registro Registro, quorum int, chaveDaEmpresa func(string) string) error {
	if quorum < 1 || len(registro.Votos) < quorum || !registro.ConfirmadoEm.Equal(registro.Comando.CriadoEm) {
		return errors.New("registro não possui certificado de quórum")
	}
	chaves := make(map[string]bool)
	for empresa, assinatura := range registro.Votos {
		chave := chaveDaEmpresa(empresa)
		if VerificarVoto(registro.Hash, assinatura, chave) {
			chaves[chave] = true
		}
	}
	if len(chaves) < quorum {
		return errors.New("registro não possui votos válidos da maioria")
	}
	return nil
}

func mensagemVoto(hash string) []byte {
	return []byte("vaijunto/voto-ledger/v1:" + hash)
}
