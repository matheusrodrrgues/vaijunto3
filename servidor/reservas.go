package main

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"vaijunto/comum"
	"vaijunto/ledger"
)

// ConfirmarReserva segura o mutex até terminar a validação e o salvamento.
// Conferir vagas sem manter essa trava deixaria dois clientes comprarem a última.
func (e *Estado) ConfirmarReserva(token, itinerarioID string) (comum.Reserva, error) {
	return e.ConfirmarReservaComEscrow(token, itinerarioID, ledger.Comando{})
}

func (e *Estado) ConfirmarReservaComEscrow(token, itinerarioID string, comando ledger.Comando) (comum.Reserva, error) {
	distribuida, err := e.itinerarioExigeTransacaoDistribuida(token, itinerarioID)
	if err != nil {
		return comum.Reserva{}, err
	}
	if distribuida {
		return e.confirmarReservaDistribuida(token, itinerarioID, comando)
	}
	return e.confirmarReservaLocal(token, itinerarioID, comando)
}

func (e *Estado) confirmarReservaLocal(token, itinerarioID string, comando ledger.Comando) (comum.Reserva, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		return comum.Reserva{}, err
	}
	pendente, existe := e.itinerarios[itinerarioID]
	if !existe || pendente.Passageiro != u.Login {
		return comum.Reserva{}, errors.New("itinerário não encontrado")
	}
	if pendente.Usado {
		return comum.Reserva{}, errors.New("este itinerário já foi utilizado")
	}
	// Primeiro confere tudo. Se faltar vaga no último trecho, não faz sentido
	// deixar o passageiro com os primeiros trechos reservados.
	for _, trecho := range pendente.Itinerario.Trechos {
		carona, existe := e.caronas[trecho.CaronaID]
		if !existe || carona.Cancelada || trecho.Indice < 0 || trecho.Indice >= len(carona.DisponiveisPorTrecho) {
			return comum.Reserva{}, errors.New("um dos trechos não está mais disponível")
		}
		if carona.DisponiveisPorTrecho[trecho.Indice] < 1 {
			return comum.Reserva{}, errors.New("um dos trechos ficou sem assento")
		}
	}
	escrowID, err := e.validarEConfirmarEscrowSemLock(u, pendente.Itinerario, comando)
	if err != nil {
		return comum.Reserva{}, err
	}

	// Agora sim: todos os trechos passaram na verificação e a trava continua ativa.
	for _, trecho := range pendente.Itinerario.Trechos {
		e.caronas[trecho.CaronaID].DisponiveisPorTrecho[trecho.Indice]--
	}
	if pendente.Itinerario.Vagas > 0 {
		pendente.Itinerario.Vagas--
	}

	e.proximaReserva++
	reserva := &comum.Reserva{
		ID:                fmt.Sprintf("RES-%03d", e.proximaReserva),
		Passageiro:        u.Login,
		NomePassageiro:    u.Nome,
		Status:            comum.StatusReservaConfirmada,
		CriadaEm:          time.Now(),
		Itinerario:        pendente.Itinerario,
		EscrowID:          escrowID,
		ComCodigoEmbarque: escrowID != "",
	}
	pendente.Usado = true
	e.reservas[reserva.ID] = reserva
	// Só informa sucesso depois de salvar. Se falhar, libera os assentos
	// e permite que esta opção seja tentada novamente.
	if err := e.salvarEstadoSemLock(); err != nil {
		delete(e.reservas, reserva.ID)
		e.proximaReserva--
		pendente.Usado = false
		e.devolverAssentosSemLock(reserva)
		_ = e.devolverEscrowIntegral(reserva, "falha ao persistir a reserva")
		return comum.Reserva{}, errors.New("não foi possível salvar a reserva")
	}
	registrar("RESERVA_CONFIRMADA usuario=%s reserva=%s itinerario=%s origem=%q destino=%q vagas_restantes=%d",
		u.Login, reserva.ID, itinerarioID, reserva.Itinerario.Origem,
		reserva.Itinerario.Destino, reserva.Itinerario.Vagas)
	return *reserva, nil
}

func (e *Estado) ListarReservas(token string) ([]comum.Reserva, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		return nil, err
	}
	if u.Perfil != comum.PerfilPassageiro {
		return nil, errors.New("operação permitida somente para passageiro")
	}
	atualizou := e.atualizarReservasLiquidadasSemLock()

	lista := make([]comum.Reserva, 0)
	for _, reserva := range e.reservas {
		if reserva.Passageiro == u.Login {
			lista = append(lista, *reserva)
		}
	}
	if atualizou {
		_ = e.salvarEstadoSemLock()
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].ID < lista[j].ID })
	return lista, nil
}

// O motorista pode iniciar um trecho em outra empresa. A confirmação chega à
// réplica local pelo ledger e esta reconciliação atualiza o estado da reserva.
func (e *Estado) atualizarReservasLiquidadasSemLock() bool {
	if e.ledger == nil {
		return false
	}
	atualizou := false
	for _, reserva := range e.reservas {
		if reserva.Status != comum.StatusReservaConfirmada || reserva.EscrowID == "" {
			continue
		}
		esc, ok := e.ledger.store.Escrow(reserva.EscrowID)
		if ok && esc.Status == ledger.EscrowLiquidado {
			reserva.Status = comum.StatusReservaConcluida
			atualizou = true
		}
		if ok && esc.Status == ledger.EscrowCancelado && esc.MotivoFinalizacao == "ausencia_embarque" {
			reserva.Status = comum.StatusReservaAusencia
			atualizou = true
		}
	}
	return atualizou
}

func (e *Estado) CancelarReserva(token, reservaID string) error {
	distribuida, err := e.reservaUsaTransacaoDistribuida(token, reservaID)
	if err != nil {
		return err
	}
	if distribuida {
		return e.cancelarReservaDistribuida(token, reservaID)
	}
	return e.cancelarReservaLocal(token, reservaID)
}

func (e *Estado) cancelarReservaLocal(token, reservaID string) error {
	e.mutex.Lock()
	defer e.mutex.Unlock()

	u, err := e.usuarioDaSessaoSemLock(token)
	if err != nil {
		return err
	}
	reserva, existe := e.reservas[reservaID]
	if !existe || reserva.Passageiro != u.Login {
		return errors.New("reserva não encontrada")
	}
	if reserva.Status != comum.StatusReservaConfirmada {
		return errors.New("a reserva já está cancelada")
	}
	if err := e.aplicarRegraCancelamento(reserva); err != nil {
		return fmt.Errorf("cancelamento financeiro recusado: %w", err)
	}

	caronasAntes, reservasAntes := e.copiarDadosSemLock()
	e.devolverAssentosSemLock(reserva)
	reserva.Status = comum.StatusReservaCancelada
	if err := e.salvarEstadoSemLock(); err != nil {
		e.caronas = caronasAntes
		e.reservas = reservasAntes
		return errors.New("não foi possível salvar o cancelamento")
	}
	registrar("RESERVA_CANCELADA usuario=%s reserva=%s", u.Login, reservaID)
	return nil
}

// copiarDadosSemLock prepara a volta ao estado anterior se o cancelamento falhar.
// As vagas precisam de slices próprios; copiar só o ponteiro não preservaria nada.
// Os trechos das reservas não são alterados durante o cancelamento.
func (e *Estado) copiarDadosSemLock() (map[string]*comum.Carona, map[string]*comum.Reserva) {
	caronas := make(map[string]*comum.Carona, len(e.caronas))
	for id, carona := range e.caronas {
		copia := copiarCarona(carona)
		caronas[id] = &copia
	}
	reservas := make(map[string]*comum.Reserva, len(e.reservas))
	for id, reserva := range e.reservas {
		copia := *reserva
		reservas[id] = &copia
	}
	return caronas, reservas
}

// devolverAssentosSemLock é compartilhada pelos dois tipos de cancelamento.
// Quem chama precisa manter o mutex travado e decidir se a devolução é devida.
func (e *Estado) devolverAssentosSemLock(reserva *comum.Reserva) {
	for _, trecho := range reserva.Itinerario.Trechos {
		if trecho.EmpresaID != "" && trecho.EmpresaID != e.empresaID {
			continue
		}
		carona, existe := e.caronas[trecho.CaronaID]
		if !existe || trecho.Indice < 0 || trecho.Indice >= len(carona.DisponiveisPorTrecho) {
			continue
		}
		if carona.DisponiveisPorTrecho[trecho.Indice] < carona.Assentos {
			carona.DisponiveisPorTrecho[trecho.Indice]++
		}
	}
}
