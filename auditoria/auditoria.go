package auditoria

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"vaijunto/ledger"
)

type Replica struct {
	EmpresaID string `json:"empresa_id"`
	Registros int    `json:"registros"`
	Digest    string `json:"digest"`
}

// Verificar confere certificados e reexecuta o histórico de cada réplica indicada.
// As chaves fixadas podem incluir nós indisponíveis quando só uma réplica é consultada.
func Verificar(ctx context.Context, fontes, chaves map[string]string) ([]Replica, *ledger.Store, error) {
	if len(fontes) == 0 || len(chaves) == 0 {
		return nil, nil, errors.New("informe ao menos uma fonte e as chaves do consórcio")
	}
	emissores := make(map[string]string, len(chaves))
	usadas := make(map[string]bool, len(chaves))
	for empresa, chave := range chaves {
		bytes, err := base64.StdEncoding.Strict().DecodeString(chave)
		if empresa == "" || err != nil || len(bytes) != ed25519.PublicKeySize || usadas[string(bytes)] {
			return nil, nil, fmt.Errorf("chave pública inválida ou repetida para %s", empresa)
		}
		usadas[string(bytes)] = true
		emissores["node:"+empresa] = chave
	}

	quorum := len(chaves)/2 + 1
	replicas := make([]Replica, 0, len(fontes))
	var estado *ledger.Store
	for _, empresa := range slices.Sorted(maps.Keys(fontes)) {
		if _, ok := chaves[empresa]; !ok {
			return replicas, nil, fmt.Errorf("fonte %s sem chave conhecida", empresa)
		}
		registros, err := consultar[[]ledger.Registro](ctx, fontes[empresa], "/records")
		if err != nil {
			return replicas, nil, fmt.Errorf("%s: %w", empresa, err)
		}
		if len(registros) == 0 {
			return replicas, nil, fmt.Errorf("%s: histórico vazio", empresa)
		}
		hashes := make(map[string]string, len(registros))
		for _, registro := range registros {
			id := registro.Comando.ID
			if _, repetido := hashes[id]; repetido {
				return replicas, nil, fmt.Errorf("%s: registro %s duplicado", empresa, id)
			}
			if err := ledger.VerificarCertificado(registro, quorum, func(id string) string { return chaves[id] }); err != nil {
				return replicas, nil, fmt.Errorf("%s, certificado de %s: %w", empresa, id, err)
			}
			hashes[id] = registro.Hash
		}
		replay, err := ledger.ReproduzirHistorico(registros, emissores)
		if err != nil {
			return replicas, nil, fmt.Errorf("%s: %w", empresa, err)
		}
		conjunto, _ := json.Marshal(hashes)
		digest := fmt.Sprintf("%x", sha256.Sum256(conjunto))
		replicas = append(replicas, Replica{EmpresaID: empresa, Registros: len(registros), Digest: digest})
		if len(replicas) > 1 && digest != replicas[0].Digest {
			return replicas, nil, fmt.Errorf("réplicas %s e %s têm conjuntos de registros diferentes", replicas[0].EmpresaID, empresa)
		}
		estado = replay
	}
	return replicas, estado, nil
}

func ColetarChaves(ctx context.Context, fontes map[string]string) (map[string]string, error) {
	chaves := make(map[string]string, len(fontes))
	for _, id := range slices.Sorted(maps.Keys(fontes)) {
		resposta, err := consultar[struct {
			EmpresaID string `json:"empresa_id"`
			Publica   string `json:"publica"`
		}](ctx, fontes[id], "/key")
		if err != nil {
			return nil, fmt.Errorf("chave de %s: %w", id, err)
		}
		if resposta.EmpresaID != id {
			return nil, fmt.Errorf("a fonte %s anunciou a identidade %s", id, resposta.EmpresaID)
		}
		chaves[id] = resposta.Publica
	}
	return chaves, nil
}

var cliente = &http.Client{Timeout: 10 * time.Second}

func consultar[T any](ctx context.Context, base, rota string) (T, error) {
	var valor T
	endereco := strings.TrimRight(base, "/") + "/api/v1/ledger" + rota
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endereco, nil)
	if err != nil {
		return valor, err
	}
	resp, err := cliente.Do(req)
	if err != nil {
		return valor, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return valor, fmt.Errorf("%s retornou HTTP %d", rota, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&valor); err != nil {
		return valor, fmt.Errorf("resposta inválida para %s: %w", rota, err)
	}
	return valor, nil
}
