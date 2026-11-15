package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"vaijunto/comum"
	"vaijunto/ledger"
)

func (e *Estado) validarComandoEscrowSemLock(u usuario, itinerario comum.Itinerario, comando ledger.Comando) (string, error) {
	if e.ledger == nil {
		return "", nil
	}
	if comando.ID == "" || comando.Tipo != ledger.OperacaoBloquearEscrow {
		return "", errors.New("ordem de escrow assinada é obrigatória")
	}
	if comando.Autor != u.CarteiraID || comando.ChavePublica != u.ChavePublica || u.CarteiraID == "" {
		return "", errors.New("ordem de pagamento não pertence ao passageiro autenticado")
	}
	if err := comando.VerificarAssinatura(); err != nil {
		return "", fmt.Errorf("assinatura do pagamento inválida: %w", err)
	}
	dados, err := ledger.DecodificarDados[ledger.DadosBloquearEscrow](comando)
	if err != nil {
		return "", err
	}
	if dados.PassageiroID != u.CarteiraID || dados.ItinerarioID != itinerario.ID || dados.EscrowID == "" {
		return "", errors.New("escrow não corresponde ao itinerário e ao passageiro")
	}
	if len(dados.Beneficiarios) != len(itinerario.Trechos) {
		return "", errors.New("escrow não contém todos os trechos")
	}
	esperados := make(map[string]int64)
	for _, t := range itinerario.Trechos {
		if t.MotoristaCarteiraID == "" {
			return "", fmt.Errorf("motorista %s não possui carteira registrada", t.Motorista)
		}
		chave := fmt.Sprintf("%s|%s/%d", t.MotoristaCarteiraID, t.CaronaID, t.Indice)
		esperados[chave] += int64(t.PrecoCentavos)
	}
	for _, b := range dados.Beneficiarios {
		chave := fmt.Sprintf("%s|%s", b.CarteiraID, b.TrechoID)
		valor, ok := esperados[chave]
		if !ok || valor != b.Valor {
			return "", errors.New("beneficiários ou valores do escrow divergem do itinerário")
		}
		delete(esperados, chave)
	}
	if len(esperados) != 0 {
		return "", errors.New("escrow omitiu trecho do itinerário")
	}
	return dados.EscrowID, nil
}

func (e *Estado) validarEConfirmarEscrowSemLock(u usuario, itinerario comum.Itinerario, comando ledger.Comando) (string, error) {
	id, err := e.validarComandoEscrowSemLock(u, itinerario, comando)
	if err != nil {
		return "", err
	}
	if e.ledger != nil {
		if _, err := e.ledger.Submeter(comando); err != nil {
			return "", fmt.Errorf("créditos não puderam ser bloqueados: %w", err)
		}
	}
	return id, nil
}

func (e *Estado) cancelarEscrowPeloNo(escrowID string, devolucao int64, retencoes []ledger.Beneficiario, motivo string) error {
	if e.ledger == nil || escrowID == "" {
		return nil
	}
	_, err := e.ledger.SubmeterDoNo(ledger.OperacaoCancelarEscrow, ledger.DadosCancelarEscrow{EscrowID: escrowID, Devolucao: devolucao, Retencoes: retencoes, Motivo: motivo})
	return err
}

func (e *Estado) liquidarEscrowPeloNo(escrowID string) error {
	if e.ledger == nil || escrowID == "" {
		return nil
	}
	_, err := e.ledger.SubmeterDoNo(ledger.OperacaoLiquidarEscrow, ledger.DadosLiquidarEscrow{EscrowID: escrowID})
	return err
}

func (e *Estado) ConsultarCarteira(token string) (comum.CarteiraResposta, error) {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	e.mutex.Unlock()
	if err != nil {
		return comum.CarteiraResposta{}, err
	}
	if e.ledger == nil || u.CarteiraID == "" {
		return comum.CarteiraResposta{}, errors.New("usuário não possui carteira no ledger")
	}
	saldo := e.ledger.store.Saldo(u.CarteiraID)
	return comum.CarteiraResposta{CarteiraID: u.CarteiraID, Disponivel: saldo.Disponivel, Bloqueado: saldo.Bloqueado}, nil
}

func (e *Estado) RecarregarCarteira(token string, dados comum.RecargaDados) (comum.RecargaResposta, error) {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	e.mutex.Unlock()
	if err != nil {
		return comum.RecargaResposta{}, err
	}
	if u.Perfil != comum.PerfilPassageiro {
		return comum.RecargaResposta{}, errors.New("somente passageiros podem recarregar a carteira")
	}
	if e.ledger == nil || u.CarteiraID == "" {
		return comum.RecargaResposta{}, errors.New("usuário não possui carteira no ledger")
	}
	referencia := strings.TrimSpace(dados.Referencia)
	if referencia == "" || len(referencia) > 100 {
		return comum.RecargaResposta{}, errors.New("referência da recarga é inválida")
	}
	if dados.MetodoSimulado != "cartao_simulado" {
		return comum.RecargaResposta{}, errors.New("método de pagamento simulado inválido")
	}
	if dados.ValorCentavos < 100 || dados.ValorCentavos > 1_000_000 {
		return comum.RecargaResposta{}, errors.New("a recarga deve ficar entre R$ 1,00 e R$ 10.000,00")
	}
	if anterior, existe := e.ledger.store.Emissao(referencia); existe {
		if anterior.CarteiraID != u.CarteiraID || anterior.Valor != dados.ValorCentavos {
			return comum.RecargaResposta{}, errors.New("referência de recarga já utilizada com outros dados")
		}
		saldo := e.ledger.store.Saldo(u.CarteiraID)
		return comum.RecargaResposta{Referencia: referencia, Status: "aprovada_anteriormente", Carteira: comum.CarteiraResposta{CarteiraID: u.CarteiraID, Disponivel: saldo.Disponivel, Bloqueado: saldo.Bloqueado}}, nil
	}
	e.ledger.garantirIdentidadeNo()
	emissao := ledger.DadosEmitirCreditos{CarteiraID: u.CarteiraID, Valor: dados.ValorCentavos, Motivo: "recarga por cartão simulado", Referencia: referencia}
	if _, err := e.ledger.SubmeterDoNo(ledger.OperacaoEmitirCreditos, emissao); err != nil {
		return comum.RecargaResposta{}, fmt.Errorf("recarga não alcançou quórum: %w", err)
	}
	saldo := e.ledger.store.Saldo(u.CarteiraID)
	registrar("RECARGA_SIMULADA usuario=%s carteira=%s referencia=%s valor_centavos=%d", u.Login, u.CarteiraID, referencia, dados.ValorCentavos)
	return comum.RecargaResposta{Referencia: referencia, Status: "aprovada", Carteira: comum.CarteiraResposta{CarteiraID: u.CarteiraID, Disponivel: saldo.Disponivel, Bloqueado: saldo.Bloqueado}}, nil
}

func (e *Estado) RegistrarAvaliacao(token string, dados comum.AvaliacaoDados) error {
	e.mutex.Lock()
	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		e.mutex.Unlock()
		return err
	}
	reserva, ok := e.reservas[dados.ReservaID]
	if !ok || reserva.Passageiro != u.Login {
		e.mutex.Unlock()
		return errors.New("reserva não encontrada")
	}
	if reserva.Status == comum.StatusReservaConfirmada && e.ledger != nil {
		if esc, existe := e.ledger.store.Escrow(reserva.EscrowID); existe && esc.Status == ledger.EscrowLiquidado {
			reserva.Status = comum.StatusReservaConcluida
			_ = e.salvarEstadoSemLock()
		}
	}
	if reserva.Status != comum.StatusReservaConcluida {
		e.mutex.Unlock()
		return errors.New("a viagem precisa estar concluída antes da avaliação")
	}
	itinerarioID := reserva.Itinerario.ID
	carteira := u.CarteiraID
	chave := u.ChavePublica
	e.mutex.Unlock()
	if e.ledger == nil {
		return errors.New("ledger indisponível")
	}
	if dados.Evento.Autor != carteira || dados.Evento.ChavePublica != chave || dados.Evento.Tipo != ledger.OperacaoRegistrarReputacao {
		return errors.New("avaliação não pertence ao passageiro autenticado")
	}
	evento, err := ledger.DecodificarDados[ledger.DadosReputacao](dados.Evento)
	if err != nil {
		return err
	}
	if evento.ItinerarioID != itinerarioID {
		return errors.New("avaliação não corresponde à reserva")
	}
	_, err = e.ledger.Submeter(dados.Evento)
	return err
}

func (e *Estado) ConsultarReputacao(token, usuarioID string) ([]ledger.EventoReputacao, error) {
	e.mutex.Lock()
	_, err := e.usuarioDaSessaoSemLock(token)
	e.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	if e.ledger == nil {
		return nil, errors.New("ledger indisponível")
	}
	if usuarioID == "" {
		return nil, errors.New("usuário da reputação é obrigatório")
	}
	return e.ledger.store.Reputacao(usuarioID), nil
}

func (e *Estado) aplicarRegraCancelamento(reserva *comum.Reserva) error {
	if e.ledger == nil || reserva.EscrowID == "" {
		return nil
	}
	escrow, ok := e.ledger.store.Escrow(reserva.EscrowID)
	if !ok {
		return errors.New("escrow da reserva não foi encontrado")
	}
	antecedencia := time.Until(reserva.Itinerario.Trechos[0].Saida)
	retencoes := []ledger.Beneficiario{}
	devolucao := escrow.ValorTotal
	motivo := "cancelamento dentro do prazo: devolução integral"
	if antecedencia < 24*time.Hour {
		devolucao = 0
		motivo = "cancelamento tardio: retenção de 20% por trecho"
		for _, b := range escrow.Beneficiarios {
			retido := b.Valor * 20 / 100
			retencoes = append(retencoes, ledger.Beneficiario{CarteiraID: b.CarteiraID, Valor: retido, EmpresaID: b.EmpresaID, TrechoID: b.TrechoID})
			devolucao += b.Valor - retido
		}
	}
	return e.cancelarEscrowPeloNo(reserva.EscrowID, devolucao, retencoes, motivo)
}

func (e *Estado) devolverEscrowIntegral(reserva *comum.Reserva, motivo string) error {
	if e.ledger == nil || reserva.EscrowID == "" {
		return nil
	}
	escrow, ok := e.ledger.store.Escrow(reserva.EscrowID)
	if !ok {
		return errors.New("escrow da reserva não foi encontrado")
	}
	return e.cancelarEscrowPeloNo(reserva.EscrowID, escrow.ValorTotal, nil, motivo)
}
