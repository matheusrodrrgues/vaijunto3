package ledger

import (
	"errors"
	"strings"
	"time"
)

// resolverEscrow atualiza os saldos do passageiro e dos beneficiários de acordo com o resultado do escrow, registrando repasses se houver.
func (s *Store) resolverEscrow(esc Escrow, agora time.Time, devolucao int64, repasses []Beneficiario, status string) {
	// atualiza o saldo do passageiro, devolvendo o valor apropriado e liberando o restante do bloqueio.
	passageiro := s.saldos[esc.PassageiroID]
	passageiro.Bloqueado -= esc.ValorTotal
	passageiro.Disponivel += devolucao
	// atualiza os saldos dos beneficiários (motoristas) e registra os repasses realizados.
	s.saldos[esc.PassageiroID] = passageiro
	for _, trecho := range repasses {
		if esc.EmpresaPagadora != "" {
			// A empresa pagadora recebe e repassa dentro da mesma operação.
			conta := "node:" + esc.EmpresaPagadora
			empresa := s.saldos[conta]
			empresa.Disponivel += trecho.Valor
			s.saldos[conta] = empresa
			empresa.Disponivel -= trecho.Valor
			s.saldos[conta] = empresa
			s.repasses = append(s.repasses, Repasse{esc.ID, esc.EmpresaPagadora, trecho.EmpresaID, trecho.CarteiraID, trecho.TrechoID, trecho.Valor, agora})
		}
		// atualiza o saldo do motorista (beneficiário) com o valor repassado.
		motorista := s.saldos[trecho.CarteiraID]
		motorista.Disponivel += trecho.Valor
		s.saldos[trecho.CarteiraID] = motorista
	}
	// atualiza o status do escrow e registra a hora da finalização.
	esc.Status, esc.FinalizadoEm = status, &agora
	s.escrows[esc.ID] = esc
}

// cancelarEscrow calcula a devolução e as retenções de um escrow de acordo com a modalidade de cancelamento e o momento do cancelamento.
func cancelamento(esc Escrow, d DadosCancelarEscrow, agora time.Time) (int64, []Beneficiario, bool) {
	if d.Modalidade == "" {
		return d.Devolucao, d.Retencoes, false
	}
	if d.Modalidade != "passageiro" || esc.PrimeiraSaida == nil || !agora.After(esc.PrimeiraSaida.Add(-24*time.Hour)) {
		return esc.ValorTotal, nil, false
	}
	// modalidade "passageiro" com cancelamento dentro de 24h da primeira saída: devolve 80% do valor total e retém 20% para os beneficiários.
	devolucao := esc.ValorTotal
	var retencoes []Beneficiario
	// calcula a devolução e as retenções de cada beneficiário proporcionalmente ao valor do trecho.
	for _, b := range esc.Beneficiarios {
		b.Valor /= 5
		if b.Valor > 0 {
			devolucao -= b.Valor
			retencoes = append(retencoes, b)
		}
	}
	return devolucao, retencoes, true
}

func (s *Store) validarAusencias(c Comando, d DadosRegistrarViagem) error {
	// valida se as ausências informadas correspondem a reservas elegíveis e não duplicadas, e se todas as reservas bloqueadas foram tratadas.
	vistos := make(map[string]bool)
	for _, p := range d.Participacoes {
		vistos[p.EscrowID] = true
	}
	for _, id := range d.Ausentes {
		esc := s.escrows[id]
		if vistos[id] || esc.Status != EscrowBloqueado || esc.PrimeiraSaida == nil || !motoristaAtendeCarona(esc, c.Autor, d.EmpresaID, d.CaronaID) {
			return errors.New("ausência sem reserva elegível ou duplicada")
		}
		vistos[id] = true
	}
	if d.ConferirEmbarques {
		for _, esc := range s.escrows {
			if esc.Status == EscrowBloqueado && esc.PrimeiraSaida != nil && motoristaAtendeCarona(esc, c.Autor, d.EmpresaID, d.CaronaID) && !vistos[esc.ID] {
				return errors.New("há reserva sem código confirmado ou indicação de ausência")
			}
		}
	}
	return nil
}

func (s *Store) validarReputacao(c Comando, d DadosReputacao) error {
	// valida se o tipo de ocorrência é válido e se a descrição da denúncia foi fornecida quando necessário.
	if d.Tipo == "denuncia" && strings.TrimSpace(d.Descricao) == "" {
		return errors.New("informe o motivo da denúncia")
	}
	for _, esc := range s.escrows {
		if esc.ItinerarioID == d.ItinerarioID && esc.PassageiroID == c.Autor && esc.PrimeiraSaida != nil {
			if d.Tipo != "avaliacao" && d.Tipo != "denuncia" {
				return errors.New("tipo de ocorrência inválido")
			}
			if d.Tipo == "avaliacao" && esc.Status != EscrowLiquidado {
				return errors.New("avaliação exige viagem concluída")
			}
		}
	}
	return nil
}

func (s *Store) Repasses(mes string) []Repasse {
	// retorna a lista de repasses realizados no mês especificado (formato "YYYY-MM"), filtrando apenas os repasses que ocorreram nesse período.
	s.mu.RLock()
	defer s.mu.RUnlock()
	repasses := []Repasse{}
	for _, r := range s.repasses {
		if r.RealizadoEm.UTC().Format("2006-01") == mes {
			repasses = append(repasses, r)
		}
	}
	return repasses
}
