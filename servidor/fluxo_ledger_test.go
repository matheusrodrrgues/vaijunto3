package main

import (
	"path/filepath"
	"testing"
	"time"

	"vaijunto/auditoria"
	"vaijunto/comum"
	"vaijunto/ledger"
)

func TestFluxoCompletoReservaEscrowPagamentoEAvaliacao(t *testing.T) {
	dir := t.TempDir()
	cfg := ConfiguracaoServidor{EmpresaID: "empresa-a", EmpresaNome: "Empresa A", TimeoutREST: time.Second, ArquivoLedger: filepath.Join(dir, "ledger.json"), ArquivoChaveNo: filepath.Join(dir, "node-key.json")}
	ld, err := NovoLedgerDistribuido(cfg)
	if err != nil {
		t.Fatal(err)
	}
	estado := NovoEstadoEmpresa("empresa-a", "Empresa A")
	estado.ledger = ld
	ld.garantirIdentidadeNo()
	criarUsuario := func(nome, login, perfil string) (ledger.ParDeChaves, string) {
		chaves, _ := ledger.GerarParDeChaves()
		carteira := ledger.CarteiraIDDaChave(chaves.Publica)
		cmd, _ := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarIdentidade, carteira, 1, ledger.DadosRegistrarIdentidade{CarteiraID: carteira, ChavePublica: chaves.Publica, Perfil: perfil}, chaves)
		if err := estado.Cadastrar(comum.CadastroDados{Nome: nome, Usuario: login, Senha: "senha123", Perfil: perfil, Identidade: cmd}); err != nil {
			t.Fatal(err)
		}
		return chaves, carteira
	}
	chavesMotorista, carteiraMotorista := criarUsuario("Motorista", "mot", comum.PerfilMotorista)
	chavesPass, carteiraPass := criarUsuario("Passageiro", "pass", comum.PerfilPassageiro)
	loginMot, err := estado.Login("mot", "senha123")
	if err != nil {
		t.Fatal(err)
	}
	data := time.Now().Add(48 * time.Hour).Format("2006-01-02")
	carona, err := estado.PublicarCarona(loginMot.Token, comum.PublicarCaronaDados{Rota: []string{"Salvador", "Feira"}, Data: data, Horario: "08:00", Assentos: 1, PrecosCentavos: []int{3500}, DuracoesMin: []int{90}})
	if err != nil {
		t.Fatal(err)
	}
	loginPass, err := estado.Login("pass", "senha123")
	if err != nil {
		t.Fatal(err)
	}
	if saldo := ld.store.Saldo(carteiraPass); saldo.Disponivel != 0 || saldo.Bloqueado != 0 {
		t.Fatalf("carteira nova deveria começar zerada: %+v", saldo)
	}
	recarga, err := estado.RecarregarCarteira(loginPass.Token, comum.RecargaDados{Referencia: "rec-fluxo", ValorCentavos: 100000, MetodoSimulado: "cartao_simulado"})
	if err != nil || recarga.Carteira.Disponivel != 100000 {
		t.Fatalf("recarga simulada falhou: %v %+v", err, recarga)
	}
	repetida, err := estado.RecarregarCarteira(loginPass.Token, comum.RecargaDados{Referencia: "rec-fluxo", ValorCentavos: 100000, MetodoSimulado: "cartao_simulado"})
	if err != nil || repetida.Carteira.Disponivel != 100000 || repetida.Status != "aprovada_anteriormente" {
		t.Fatalf("recarga repetida deveria ser idempotente: %v %+v", err, repetida)
	}
	resultado, err := estado.BuscarItinerariosDetalhado(loginPass.Token, comum.BuscarItinerariosDados{Origem: "Salvador", Destino: "Feira", Data: data})
	if err != nil || len(resultado.Itinerarios) != 1 {
		t.Fatalf("busca falhou: %v %+v", err, resultado)
	}
	iti := resultado.Itinerarios[0]
	if iti.Trechos[0].MotoristaCarteiraID != carteiraMotorista {
		t.Fatalf("carteira do motorista não acompanhou o trecho: %+v", iti.Trechos[0])
	}
	escrowID, err := ledger.NovoIDEscrow()
	if err != nil {
		t.Fatal(err)
	}
	codigo := ledger.CodigoEmbarque(chavesPass, escrowID, "empresa-a", carona.ID)
	dadosEscrow := ledger.DadosBloquearEscrow{
		EscrowID: escrowID, ItinerarioID: iti.ID, PassageiroID: carteiraPass, EmpresaPagadora: "empresa-a",
		PrimeiraSaida: &iti.Trechos[0].Saida,
		Beneficiarios: []ledger.Beneficiario{{
			CarteiraID: carteiraMotorista, Valor: 3500, EmpresaID: "empresa-a",
			TrechoID: carona.ID + "/0", HashEmbarque: ledger.HashCodigoEmbarque(codigo),
		}},
	}
	escrowAlheio, err := ledger.NovoComandoAssinado(ledger.OperacaoBloquearEscrow, carteiraPass, 2, dadosEscrow, chavesMotorista)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := estado.ConfirmarReservaComEscrow(loginPass.Token, iti.ID, escrowAlheio); err == nil {
		t.Fatal("servidor aceitou bloquear a carteira do passageiro com outra chave")
	}
	if saldo := ld.store.Saldo(carteiraPass); saldo != (ledger.Saldo{Disponivel: 100000}) {
		t.Fatalf("tentativa de usar chave alheia alterou o saldo: %+v", saldo)
	}
	cmdEscrow, err := ledger.NovoComandoAssinado(ledger.OperacaoBloquearEscrow, carteiraPass, 2, dadosEscrow, chavesPass)
	if err != nil {
		t.Fatal(err)
	}
	reserva, err := estado.ConfirmarReservaComEscrow(loginPass.Token, iti.ID, cmdEscrow)
	if err != nil {
		t.Fatal(err)
	}
	if reserva.EscrowID != escrowID {
		t.Fatalf("escrow não associado: %+v", reserva)
	}
	if saldo := ld.store.Saldo(carteiraPass); saldo.Disponivel != 96500 || saldo.Bloqueado != 3500 {
		t.Fatalf("saldo após reserva incorreto: %+v", saldo)
	}
	embarcar := func(codigoInformado string) comum.IniciarCorridaDados {
		t.Helper()
		dados := ledger.DadosRegistrarViagem{ViagemID: "trip-fluxo", EmpresaID: "empresa-a", CaronaID: carona.ID, ConferirEmbarques: true, Participacoes: []ledger.ParticipacaoViagem{{ItinerarioID: iti.ID, PassageiroID: carteiraPass, EscrowID: reserva.EscrowID, CodigoEmbarque: codigoInformado}}}
		viagem, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarViagem, carteiraMotorista, 2, dados, chavesMotorista)
		if err != nil {
			t.Fatal(err)
		}
		return comum.IniciarCorridaDados{CaronaID: carona.ID, Evento: viagem}
	}
	for _, invalido := range []string{"", ledger.CodigoEmbarque(chavesPass, reserva.EscrowID, "empresa-b", carona.ID)} {
		pedido := embarcar(invalido)
		if _, err := estado.IniciarCorrida(loginMot.Token, pedido); err == nil {
			t.Fatal("servidor aceitou embarque sem o código daquela carona")
		}
		if err := ld.store.Preparar(pedido.Evento, time.Second); err == nil {
			t.Fatal("réplica aceitou embarque sem o código daquela carona")
		}
	}
	pedido := embarcar(codigo)
	resultadoViagem, err := estado.IniciarCorrida(loginMot.Token, pedido)
	if err != nil {
		t.Fatal(err)
	}
	if resultadoViagem.Presentes != 1 || ld.store.Saldo(carteiraMotorista).Disponivel != 0 {
		t.Fatalf("registro de embarque incompleto: %+v", resultadoViagem)
	}
	if _, err := estado.IniciarCorrida(loginMot.Token, pedido); err == nil {
		t.Fatal("servidor aceitou reaproveitar o código após o embarque")
	}
	conclusao, err := ledger.NovoComandoAssinado(ledger.OperacaoConcluirCarona, carteiraMotorista, 3, ledger.DadosConcluirCarona{EmpresaID: "empresa-a", CaronaID: carona.ID}, chavesMotorista)
	if err != nil {
		t.Fatal(err)
	}
	if err := estado.ConcluirCorrida(loginMot.Token, comum.IniciarCorridaDados{CaronaID: carona.ID, Evento: conclusao}); err != nil {
		t.Fatal(err)
	}
	if repasses := ld.store.Repasses(conclusao.CriadoEm.Format("2006-01")); len(repasses) != 1 || repasses[0].Valor != 3500 {
		t.Fatalf("repasse não disponível para acerto: %+v", repasses)
	}
	if saldo := ld.store.Saldo(carteiraMotorista); saldo.Disponivel != 3500 {
		t.Fatalf("motorista não recebeu atomicamente: %+v", saldo)
	}
	reservas, err := estado.ListarReservas(loginPass.Token)
	if err != nil || len(reservas) != 1 || reservas[0].Status != comum.StatusReservaConcluida {
		t.Fatalf("reserva não reconciliada após a viagem: %v %+v", err, reservas)
	}
	dadosAvaliacao := ledger.DadosReputacao{
		EventoID: "rep-fluxo", ItinerarioID: iti.ID, AlvoID: carteiraMotorista,
		Tipo: "avaliacao", Nota: 5, Descricao: "ótima viagem",
	}
	eventoAlheio, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarReputacao, carteiraPass, 3, dadosAvaliacao, chavesMotorista)
	if err != nil {
		t.Fatal(err)
	}
	if err := estado.RegistrarAvaliacao(loginPass.Token, comum.AvaliacaoDados{ReservaID: reserva.ID, Evento: eventoAlheio}); err == nil {
		t.Fatal("servidor aceitou avaliar em nome do passageiro com outra chave")
	}
	evento, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarReputacao, carteiraPass, 3, dadosAvaliacao, chavesPass)
	if err != nil {
		t.Fatal(err)
	}
	if err := estado.RegistrarAvaliacao(loginPass.Token, comum.AvaliacaoDados{ReservaID: reserva.ID, Evento: evento}); err != nil {
		t.Fatal(err)
	}
	if eventos := ld.store.Reputacao(carteiraMotorista); len(eventos) != 1 || eventos[0].Nota != 5 {
		t.Fatalf("reputação não registrada: %+v", eventos)
	}
	if err := ld.store.Auditar(); err != nil {
		t.Fatal(err)
	}
	historico, err := auditoria.Consultar(ld.store, "", iti.ID)
	if err != nil || len(historico.Escrows) != 1 || historico.Escrows[0].Status != ledger.EscrowLiquidado ||
		len(historico.Repasses) != 1 || historico.Repasses[0].Valor != 3500 || len(historico.Reputacao) != 1 {
		t.Fatalf("auditoria do itinerário: %v %+v", err, historico)
	}
	if len(historico.Eventos) != 4 || historico.Eventos[1].Tipo != ledger.OperacaoRegistrarViagem {
		t.Fatalf("histórico do itinerário incompleto: %+v", historico.Eventos)
	}
}
