package main

import (
	"fmt"
	"strconv"
	"strings"

	"vaijunto/comum"
	"vaijunto/ledger"
	"vaijunto/terminal"
)

// consultarCarteira solicita o saldo da carteira do usuário logado e exibe na tela.
func consultarCarteira(conexao *comum.ConexaoTCP) {
	if !estaLogado(conexao) {
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoConsultarCarteira, nil)
	if !mostrarErro(resposta, err) {
		return
	}
	saldo, err := comum.LerDados[comum.CarteiraResposta](resposta)
	if err != nil {
		fmt.Println("Resposta inválida:", err)
		return
	}
	fmt.Println("\n--- Meu saldo em créditos do VaiJunto ---")
	fmt.Println("Saldo disponível:", terminal.FormatarDinheiro(int(saldo.Disponivel)))
	fmt.Println("Saldo reservado para viagens:", terminal.FormatarDinheiro(int(saldo.Bloqueado)))
	fmt.Println("ID da carteira:", saldo.CarteiraID)
}

// recarregarCarteira solicita o valor da recarga e realiza o processo de recarga da carteira.
func recarregarCarteira(conexao *comum.ConexaoTCP) {
	if !estaLogado(conexao) {
		return
	}
	fmt.Println("\n--- Recarregar conta (simulação acadêmica) ---")
	valor := entrada.DinheiroCentavos("Valor da recarga: R$ ")
	if valor < 100 || valor > 1_000_000 {
		fmt.Println("Informe um valor entre R$ 1,00 e R$ 10.000,00.")
		return
	}
	fmt.Println("Forma de pagamento: cartão de demonstração **** 4242")
	fmt.Println("Nenhum dado real de cartão será solicitado ou armazenado.")
	fmt.Println("Total:", terminal.FormatarDinheiro(valor))
	if strings.ToLower(entrada.Texto("Confirmar pagamento simulado? (s/n): ")) != "s" {
		fmt.Println("Recarga cancelada.")
		return
	}
	referencia, err := ledger.NovoID("rec")
	if err != nil {
		fmt.Println("Não foi possível gerar a referência da recarga:", err)
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoRecarregarCarteira, comum.RecargaDados{Referencia: referencia, ValorCentavos: int64(valor), MetodoSimulado: "cartao_simulado"})
	if !mostrarErro(resposta, err) {
		return
	}
	resultado, err := comum.LerDados[comum.RecargaResposta](resposta)
	if err != nil {
		fmt.Println("Pagamento aprovado, mas a resposta de saldo é inválida:", err)
		return
	}
	fmt.Println("Pagamento simulado aprovado!")
	fmt.Println("Referência:", resultado.Referencia)
	fmt.Println("Novo saldo disponível:", terminal.FormatarDinheiro(int(resultado.Carteira.Disponivel)))
}

// avaliarMotorista solicita a avaliação de um motorista.
func avaliarMotorista(conexao *comum.ConexaoTCP) {
	registrarOcorrencia(conexao, "avaliacao")
}

func registrarOcorrencia(conexao *comum.ConexaoTCP, tipo string) {
	if conexao.Identidade == nil {
		fmt.Println("Identidade criptográfica indisponível.")
		return
	}
	reservas, ok := obterReservas(conexao)
	if !ok {
		return
	}
	concluidas := []comum.Reserva{}
	for _, r := range reservas {
		if tipo == "denuncia" || r.Status == comum.StatusReservaConcluida {
			concluidas = append(concluidas, r)
		}
	}
	if len(concluidas) == 0 {
		fmt.Println("Não há reserva disponível para esta ocorrência.")
		return
	}
	for i, r := range concluidas {
		mostrarReserva(i+1, r)
	}
	escolha := entrada.Opcao("Escolha a viagem (0 para voltar): ", len(concluidas))
	if escolha == 0 {
		return
	}
	reserva := concluidas[escolha-1]
	tipos := []comum.TrechoItinerario{}
	vistos := map[string]bool{}
	for _, t := range reserva.Itinerario.Trechos {
		if t.MotoristaCarteiraID != "" && !vistos[t.MotoristaCarteiraID] {
			tipos = append(tipos, t)
			vistos[t.MotoristaCarteiraID] = true
		}
	}
	if len(tipos) == 0 {
		fmt.Println("Nenhum motorista com carteira registrada.")
		return
	}
	for i, t := range tipos {
		fmt.Printf("%d) %s (%s)\n", i+1, t.Motorista, t.MotoristaCarteiraID)
	}
	alvo := entrada.Opcao("Escolha o motorista: ", len(tipos))
	if alvo == 0 {
		return
	}
	nota := 0
	if tipo == "avaliacao" {
		var err error
		nota, err = strconv.Atoi(entrada.Texto("Nota de 1 a 5: "))
		if err != nil || nota < 1 || nota > 5 {
			fmt.Println("Nota inválida.")
			return
		}
	}
	descricao := entrada.Texto("Comentário: ")
	eventoID, err := ledger.NovoID("rep")
	if err != nil {
		fmt.Println(err)
		return
	}
	cmd, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarReputacao, conexao.CarteiraID, conexao.NonceLedger+1, ledger.DadosReputacao{EventoID: eventoID, ItinerarioID: reserva.Itinerario.ID, AlvoID: tipos[alvo-1].MotoristaCarteiraID, Tipo: tipo, Nota: nota, Descricao: descricao}, conexao.Identidade.Chaves)
	if err != nil {
		fmt.Println(err)
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoRegistrarAvaliacao, comum.AvaliacaoDados{ReservaID: reserva.ID, Evento: cmd})
	if mostrarErro(resposta, err) {
		conexao.NonceLedger++
		fmt.Println(resposta.Mensagem)
	}
}

func consultarReputacao(conexao *comum.ConexaoTCP) {
	if !estaLogado(conexao) {
		return
	}
	usuario := entrada.Texto("ID público da carteira: ")
	resposta, err := conexao.Enviar(comum.AcaoConsultarReputacao, comum.ReputacaoConsulta{UsuarioID: usuario})
	if !mostrarErro(resposta, err) {
		return
	}
	eventos, err := comum.LerDados[[]ledger.EventoReputacao](resposta)
	if err != nil {
		fmt.Println("Resposta inválida:", err)
		return
	}
	if len(eventos) == 0 {
		fmt.Println("Nenhuma ocorrência registrada.")
		return
	}
	for _, e := range eventos {
		fmt.Printf("%s | %s | autor %s | nota %d | %s\n", e.CriadoEm.Format("02/01/2006 15:04"), e.Tipo, e.AutorID, e.Nota, e.Descricao)
	}
}
