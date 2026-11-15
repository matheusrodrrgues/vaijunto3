package comum

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"vaijunto/ledger"
)

var nomeIdentidadeSeguro = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

type IdentidadeCliente struct {
	Usuario    string             `json:"usuario"`
	Perfil     string             `json:"perfil"`
	CarteiraID string             `json:"carteira_id"`
	Chaves     ledger.ParDeChaves `json:"chaves"`
}

func NovaIdentidadeCliente(usuario, perfil string) (IdentidadeCliente, ledger.Comando, error) {
	usuario = strings.ToLower(strings.TrimSpace(usuario))
	if !nomeIdentidadeSeguro.MatchString(usuario) {
		return IdentidadeCliente{}, ledger.Comando{}, errors.New("usuário inválido para identidade local")
	}
	chaves, err := ledger.GerarParDeChaves()
	if err != nil {
		return IdentidadeCliente{}, ledger.Comando{}, err
	}
	identidade := IdentidadeCliente{Usuario: usuario, Perfil: perfil, CarteiraID: ledger.CarteiraIDDaChave(chaves.Publica), Chaves: chaves}
	comando, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarIdentidade, identidade.CarteiraID, 1,
		ledger.DadosRegistrarIdentidade{CarteiraID: identidade.CarteiraID, ChavePublica: chaves.Publica, Perfil: perfil}, chaves)
	return identidade, comando, err
}

func SalvarIdentidadeCliente(i IdentidadeCliente) error {
	caminho, err := caminhoIdentidade(i.Usuario, i.Perfil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		return err
	}
	brutos, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(caminho, brutos, 0o600)
}

func CarregarIdentidadeCliente(usuario, perfil string) (IdentidadeCliente, error) {
	caminho, err := caminhoIdentidade(usuario, perfil)
	if err != nil {
		return IdentidadeCliente{}, err
	}
	brutos, err := os.ReadFile(caminho)
	if err != nil {
		return IdentidadeCliente{}, err
	}
	var i IdentidadeCliente
	if err := json.Unmarshal(brutos, &i); err != nil {
		return IdentidadeCliente{}, err
	}
	if i.CarteiraID != ledger.CarteiraIDDaChave(i.Chaves.Publica) || i.Chaves.Privada == "" {
		return IdentidadeCliente{}, errors.New("identidade local inválida")
	}
	return i, nil
}

func caminhoIdentidade(usuario, perfil string) (string, error) {
	usuario = strings.ToLower(strings.TrimSpace(usuario))
	perfil = strings.ToLower(strings.TrimSpace(perfil))
	if !nomeIdentidadeSeguro.MatchString(usuario) || !nomeIdentidadeSeguro.MatchString(perfil) {
		return "", errors.New("nome de identidade inválido")
	}
	base := strings.TrimSpace(os.Getenv("VAIJUNTO_IDENTIDADES_DIR"))
	if base == "" {
		base = "identidades"
	}
	return filepath.Join(base, perfil+"-"+usuario+".json"), nil
}
