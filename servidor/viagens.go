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
	if !existe || carona.Cancelada || carona.Motorista != u.Login {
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
	if !existe || carona.Cancelada || carona.Motorista != u.Login {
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
	if !dados.ConferirEmbarques {
		return comum.IniciarCorridaResposta{}, errors.New("confirme os embarques e as ausências antes de iniciar")
	}
	if _, iniciada := e.ledger.store.Viagem(empresaID, requisicao.CaronaID); iniciada {
		return comum.IniciarCorridaResposta{}, errors.New("esta corrida já foi iniciada")
	}

	elegiveis := e.ledger.store.PassageirosDaCarona(empresaID, requisicao.CaronaID, carteira)
	permitidos := make(map[string]string, len(elegiveis))
	for _, p := range elegiveis {
		permitidos[chaveParticipacao(p.EscrowID, p.ItinerarioID, p.PassageiroID)] = p.HashEmbarque
	}
	vistos := map[string]bool{}
	for _, p := range dados.Participacoes {
		chave := chaveParticipacao(p.EscrowID, p.ItinerarioID, p.PassageiroID)
		if permitidos[chave] == "" || vistos[chave] {
			return comum.IniciarCorridaResposta{}, errors.New("lista de passageiros contém participação não elegível ou repetida")
		}
		vistos[chave] = true
		if ledger.HashCodigoEmbarque(p.CodigoEmbarque) != permitidos[chave] {
			return comum.IniciarCorridaResposta{}, errors.New("código de embarque inválido")
		}
	}
	for _, id := range dados.Ausentes {
		elegivel := false
		for _, p := range elegiveis {
			if p.EscrowID == id {
				elegivel = true
				break
			}
		}
		if !elegivel {
			return comum.IniciarCorridaResposta{}, errors.New("ausência sem reserva elegível")
		}
	}
	if _, err := e.ledger.Submeter(comando); err != nil {
		return comum.IniciarCorridaResposta{}, fmt.Errorf("viagem não alcançou quórum: %w", err)
	}

	registrar("CORRIDA_INICIADA motorista=%s carona=%s presentes=%d", u.Login, requisicao.CaronaID, len(dados.Participacoes))
	return comum.IniciarCorridaResposta{ViagemID: dados.ViagemID, Presentes: len(dados.Participacoes)}, nil
}

func (e *Estado) ConcluirCorrida(token string, req comum.IniciarCorridaDados) error {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	carona := e.caronas[req.CaronaID]
	dono := carona != nil && carona.Motorista == u.Login && !carona.Cancelada
	e.mutex.Unlock()
	if err != nil {
		return err
	}
	if !dono || e.ledger == nil || req.Evento.Tipo != ledger.OperacaoConcluirCarona || req.Evento.Autor != u.CarteiraID || req.Evento.ChavePublica != u.ChavePublica {
		return errors.New("conclusão exige assinatura do motorista responsável")
	}
	d, err := ledger.DecodificarDados[ledger.DadosConcluirCarona](req.Evento)
	if err != nil || d.EmpresaID != e.empresaID || d.CaronaID != req.CaronaID {
		return errors.New("conclusão não corresponde à carona")
	}
	_, err = e.ledger.Submeter(req.Evento)
	return err
}

func chaveParticipacao(escrowID, itinerarioID, passageiroID string) string {
	return escrowID + "|" + itinerarioID + "|" + passageiroID
}
