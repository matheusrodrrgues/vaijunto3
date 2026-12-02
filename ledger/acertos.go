package ledger

import (
	"errors"
	"strings"
	"time"
)

func (s *Store) resolverEscrow(esc Escrow, agora time.Time, devolucao int64, repasses []Beneficiario, status string) {
	passageiro := s.saldos[esc.PassageiroID]
	passageiro.Bloqueado -= esc.ValorTotal
	passageiro.Disponivel += devolucao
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
		motorista := s.saldos[trecho.CarteiraID]
		motorista.Disponivel += trecho.Valor
		s.saldos[trecho.CarteiraID] = motorista
	}
	esc.Status, esc.FinalizadoEm = status, &agora
	s.escrows[esc.ID] = esc
}

func cancelamento(esc Escrow, d DadosCancelarEscrow, agora time.Time) (int64, []Beneficiario, bool) {
	if d.Modalidade == "" {
		return d.Devolucao, d.Retencoes, false
	}
	if d.Modalidade != "passageiro" || esc.PrimeiraSaida == nil || !agora.After(esc.PrimeiraSaida.Add(-24*time.Hour)) {
		return esc.ValorTotal, nil, false
	}
	devolucao := esc.ValorTotal
	var retencoes []Beneficiario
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
