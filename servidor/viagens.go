package main

import (
	"errors"
	"fmt"

	"vaijunto/comum"
	"vaijunto/ledger"
)

// ListarEmbarques usa o ledger, e não somente as reservas locais. Assim o
// motorista de um trecho remoto também enxerga as carteiras que podem embarcar.
func (e *Estado) ListarEmbarques(token, caronaID string) ([]ledger.PassageiroCarona, error) {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		e.mutex.Unlock()
		return nil, err
	}
	carona, existe := e.caronas[caronaID]
	if !existe || carona.Motorista != u.Login {
		e.mutex.Unlock()
		return nil, errors.New("carona não encontrada ou pertence a outro motorista")
	}
	carteira := u.CarteiraID
	empresaID := e.empresaID
	e.mutex.Unlock()
	if e.ledger == nil || carteira == "" {
		return nil, errors.New("motorista não possui identidade no ledger")
	}
	if _, iniciada := e.ledger.store.Viagem(empresaID, caronaID); iniciada {
		return nil, errors.New("esta corrida já foi iniciada")
	}
	return e.ledger.store.PassageirosDaCarona(empresaID, caronaID, carteira), nil
}

func (e *Estado) IniciarCorrida(token string, requisicao comum.IniciarCorridaDados) (comum.IniciarCorridaResposta, error) {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		e.mutex.Unlock()
		return comum.IniciarCorridaResposta{}, err
	}
	carona, existe := e.caronas[requisicao.CaronaID]
	if !existe || carona.Motorista != u.Login {
		e.mutex.Unlock()
		return comum.IniciarCorridaResposta{}, errors.New("carona não encontrada ou pertence a outro motorista")
	}
	carteira, chave, empresaID := u.CarteiraID, u.ChavePublica, e.empresaID
	e.mutex.Unlock()

	if e.ledger == nil || carteira == "" {
		return comum.IniciarCorridaResposta{}, errors.New("motorista não possui identidade no ledger")
	}
	comando := requisicao.Evento
	if comando.Tipo != ledger.OperacaoRegistrarViagem || comando.Autor != carteira || comando.ChavePublica != chave {
		return comum.IniciarCorridaResposta{}, errors.New("registro da viagem não pertence ao motorista autenticado")
	}
	if err := comando.VerificarAssinatura(); err != nil {
		return comum.IniciarCorridaResposta{}, fmt.Errorf("assinatura da viagem inválida: %w", err)
	}
	dados, err := ledger.DecodificarDados[ledger.DadosRegistrarViagem](comando)
	if err != nil {
		return comum.IniciarCorridaResposta{}, err
	}
	if dados.EmpresaID != empresaID || dados.CaronaID != requisicao.CaronaID || dados.ViagemID == "" {
		return comum.IniciarCorridaResposta{}, errors.New("registro não corresponde à carona escolhida")
	}

	elegiveis := e.ledger.store.PassageirosDaCarona(empresaID, requisicao.CaronaID, carteira)
	permitidos := make(map[string]bool, len(elegiveis))
	for _, p := range elegiveis {
		permitidos[chaveParticipacao(p.EscrowID, p.ItinerarioID, p.PassageiroID)] = true
	}
	vistos := map[string]bool{}
	for _, p := range dados.Participacoes {
		chave := chaveParticipacao(p.EscrowID, p.ItinerarioID, p.PassageiroID)
		if !permitidos[chave] || vistos[chave] {
			return comum.IniciarCorridaResposta{}, errors.New("lista de passageiros contém participação não elegível ou repetida")
		}
		vistos[chave] = true
	}
	if _, err := e.ledger.Submeter(comando); err != nil {
		return comum.IniciarCorridaResposta{}, fmt.Errorf("viagem não alcançou quórum: %w", err)
	}

	pagos := 0
	escrows := map[string]bool{}
	for _, p := range dados.Participacoes {
		escrows[p.EscrowID] = true
	}
	for escrowID := range escrows {
		if !e.ledger.store.ProntoParaLiquidar(escrowID) {
			continue
		}
		if err := e.liquidarEscrowPeloNo(escrowID); err != nil {
			return comum.IniciarCorridaResposta{ViagemID: dados.ViagemID, Presentes: len(dados.Participacoes), PagamentosFeitos: pagos}, fmt.Errorf("viagem registrada; pagamento %s aguarda recuperação: %w", escrowID, err)
		}
		pagos++
	}
	registrar("CORRIDA_INICIADA motorista=%s carona=%s presentes=%d pagamentos=%d", u.Login, requisicao.CaronaID, len(dados.Participacoes), pagos)
	return comum.IniciarCorridaResposta{ViagemID: dados.ViagemID, Presentes: len(dados.Participacoes), PagamentosFeitos: pagos}, nil
}

func chaveParticipacao(escrowID, itinerarioID, passageiroID string) string {
	return escrowID + "|" + itinerarioID + "|" + passageiroID
}
