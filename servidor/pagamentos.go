package main

import (
	"errors"
	"fmt"
	"strings"

	"vaijunto/comum"
	"vaijunto/ledger"
)

// validarComandoEscrowSemLock valida se o comando de bloqueio de escrow é válido para o passageiro e itinerário fornecidos.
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
	if len(itinerario.Trechos) == 0 || dados.PrimeiraSaida == nil || !dados.PrimeiraSaida.Equal(itinerario.Trechos[0].Saida) || dados.EmpresaPagadora != e.empresaID {
		return "", errors.New("empresa pagadora ou primeira saída diverge da reserva")
	}
	if len(dados.Beneficiarios) != len(itinerario.Trechos) {
		return "", errors.New("escrow não contém todos os trechos")
	}
	esperados := make(map[string]int64)
	for _, t := range itinerario.Trechos {
		if t.MotoristaCarteiraID == "" {
			return "", fmt.Errorf("motorista %s não possui carteira registrada", t.Motorista)
		}
		chave := fmt.Sprintf("%s|%s|%s/%d", t.EmpresaID, t.MotoristaCarteiraID, t.CaronaID, t.Indice)
		esperados[chave] += int64(t.PrecoCentavos)
	}
	hashesPorCarona := make(map[[2]string]string)
	for _, b := range dados.Beneficiarios {
		chave := fmt.Sprintf("%s|%s|%s", b.EmpresaID, b.CarteiraID, b.TrechoID)
		valor, ok := esperados[chave]
		if !ok || valor != b.Valor {
			return "", errors.New("beneficiários ou valores do escrow divergem do itinerário")
		}
		delete(esperados, chave)
		caronaID, _, _ := strings.Cut(b.TrechoID, "/")
		carona := [2]string{b.EmpresaID, caronaID}
		if anterior := hashesPorCarona[carona]; !ledger.HashEmbarqueValido(b.HashEmbarque) || (anterior != "" && anterior != b.HashEmbarque) {
			return "", errors.New("a reserva exige um código de embarque por carona")
		}
		hashesPorCarona[carona] = b.HashEmbarque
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

func (e *Estado) cancelarEscrowPeloNo(escrowID string, motivo string) error {
	if e.ledger == nil || escrowID == "" {
		return nil
	}
	return e.cancelarPelaRede(escrowID, "integral", motivo)
}

// cancelarPelaRede cancela um escrow na rede, usando o nó atual como ponto de entrada.
func (e *Estado) cancelarPelaRede(escrowID, modalidade, motivo string) error {
	if escrow, ok := e.ledger.store.Escrow(escrowID); ok && escrow.Status == ledger.EscrowCancelado {
		return nil
	}
	_, err := e.ledger.SubmeterDoNo(ledger.OperacaoCancelarEscrow, ledger.DadosCancelarEscrow{EscrowID: escrowID, Modalidade: modalidade, Motivo: motivo})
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

// RecarregarCarteira recarrega a carteira de um usuário com base em dados fornecidos.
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
	evento, err := ledger.DecodificarDados[ledger.DadosReputacao](dados.Evento)
	if err != nil || (evento.Tipo != "avaliacao" && evento.Tipo != "denuncia") {
		e.mutex.Unlock()
		return errors.New("ocorrência inválida")
	}
	if evento.Tipo == "avaliacao" && reserva.Status != comum.StatusReservaConcluida {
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
	return e.cancelarPelaRede(reserva.EscrowID, "passageiro", "cancelamento solicitado pelo passageiro")
}

func (e *Estado) devolverEscrowIntegral(reserva *comum.Reserva, motivo string) error {
	if e.ledger == nil || reserva.EscrowID == "" {
		return nil
	}
	return e.cancelarEscrowPeloNo(reserva.EscrowID, motivo)
}
