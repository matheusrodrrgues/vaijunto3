package auditoria

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"vaijunto/ledger"
)

type Evento struct {
	ID       string              `json:"id"`
	Tipo     ledger.TipoOperacao `json:"tipo"`
	Autor    string              `json:"autor"`
	Hash     string              `json:"hash"`
	Instante time.Time           `json:"instante"`
	Dados    json.RawMessage     `json:"dados"`
}

type Historico struct {
	Carteira   string                   `json:"carteira_id,omitempty"`
	Itinerario string                   `json:"itinerario_id,omitempty"`
	Identidade *ledger.Identidade       `json:"identidade,omitempty"`
	Saldo      *ledger.Saldo            `json:"saldo,omitempty"`
	Escrows    []ledger.Escrow          `json:"escrows,omitempty"`
	Repasses   []ledger.Repasse         `json:"repasses,omitempty"`
	Reputacao  []ledger.EventoReputacao `json:"reputacao,omitempty"`
	Eventos    []Evento                 `json:"eventos"`
}

// Consultar filtra o estado reconstruído por ID da carteira ou do itinerário.
func Consultar(store *ledger.Store, carteira, itinerario string) (Historico, error) {
	historico := Historico{Carteira: carteira, Itinerario: itinerario, Eventos: []Evento{}}
	if (carteira == "") == (itinerario == "") {
		return historico, fmt.Errorf("informe uma carteira ou um itinerário")
	}
	if carteira != "" {
		identidade, ok := store.Identidade(carteira)
		if !ok {
			return historico, fmt.Errorf("carteira %s não encontrada", carteira)
		}
		saldo := store.Saldo(carteira)
		historico.Identidade, historico.Saldo = &identidade, &saldo
		historico.Reputacao = store.Reputacao(carteira)
	}

	registros := store.Registros()
	escrows := make(map[string]bool)
	meses := make(map[string][]ledger.Repasse)
	carteiras := make(map[string]bool)
	for _, registro := range registros {
		if registro.Comando.Tipo != ledger.OperacaoBloquearEscrow {
			continue
		}
		dados, _ := ledger.DecodificarDados[ledger.DadosBloquearEscrow](registro.Comando)
		_, carteiraEnvolvida := registro.Anteriores["carteira:"+carteira]
		if (itinerario == "" || dados.ItinerarioID != itinerario) && (carteira == "" || !carteiraEnvolvida) {
			continue
		}
		escrow, _ := store.Escrow(dados.EscrowID)
		escrows[escrow.ID] = true
		carteiras[escrow.PassageiroID] = true
		historico.Escrows = append(historico.Escrows, escrow)
		for _, beneficiario := range escrow.Beneficiarios {
			carteiras[beneficiario.CarteiraID] = true
		}
		if escrow.FinalizadoEm != nil {
			mes := escrow.FinalizadoEm.UTC().Format("2006-01")
			if _, existe := meses[mes]; !existe {
				meses[mes] = store.Repasses(mes)
			}
			for _, repasse := range meses[mes] {
				if repasse.EscrowID == escrow.ID {
					historico.Repasses = append(historico.Repasses, repasse)
				}
			}
		}
	}
	if itinerario != "" && len(escrows) == 0 {
		return historico, fmt.Errorf("itinerário %s sem registros no ledger", itinerario)
	}
	if itinerario != "" {
		for id := range carteiras {
			for _, evento := range store.Reputacao(id) {
				if evento.ItinerarioID == itinerario {
					historico.Reputacao = append(historico.Reputacao, evento)
				}
			}
		}
	}

	for _, registro := range registros {
		comando := registro.Comando
		_, carteiraEnvolvida := registro.Anteriores["carteira:"+carteira]
		_, reputacaoEnvolvida := registro.Anteriores["reputacao:"+carteira]
		incluir := carteira != "" && (comando.Autor == carteira || carteiraEnvolvida || reputacaoEnvolvida)
		for recurso := range registro.Anteriores {
			if id, ok := strings.CutPrefix(recurso, "escrow:"); ok && escrows[id] {
				incluir = true
			}
		}
		if comando.Tipo == ledger.OperacaoRegistrarReputacao && itinerario != "" {
			dados, _ := ledger.DecodificarDados[ledger.DadosReputacao](comando)
			incluir = incluir || dados.ItinerarioID == itinerario
		}
		if incluir {
			dados := comando.Dados
			if comando.Tipo == ledger.OperacaoRegistrarViagem {
				viagem, _ := ledger.DecodificarDados[ledger.DadosRegistrarViagem](comando)
				for i := range viagem.Participacoes {
					viagem.Participacoes[i].CodigoEmbarque = ""
				}
				dados, _ = json.Marshal(viagem)
			}
			historico.Eventos = append(historico.Eventos, Evento{comando.ID, comando.Tipo, comando.Autor, registro.Hash, registro.ConfirmadoEm, dados})
		}
	}
	return historico, nil
}
