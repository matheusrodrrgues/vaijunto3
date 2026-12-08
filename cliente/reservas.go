package main

import (
	"fmt"
	"strings"

	"vaijunto/comum"
	"vaijunto/ledger"
	"vaijunto/terminal"
)

// envia a requisição de reserva para o servidor e mostra a resposta.
func confirmarReserva(conexao *comum.ConexaoTCP, itinerario comum.Itinerario) {
	confirmacao := strings.ToLower(entrada.Texto(fmt.Sprintf(
		"Confirmar reserva por %s? (s/n): ", terminal.FormatarDinheiro(itinerario.PrecoCentavos))))
	if confirmacao != "s" {
		fmt.Println("Reserva não realizada.")
		return
	}
	// envia a requisição de reserva para o servidor e mostra a resposta.
	if conexao.Identidade == nil || conexao.CarteiraID == "" {
		fmt.Println("Esta conta não possui chave criptográfica para autorizar pagamentos.")
		return
	}
	// cria uma ordem de pagamento (escrow) para o itinerário selecionado, com os trechos e motoristas correspondentes.
	escrowID, err := ledger.NovoIDEscrow()
	if err != nil {
		fmt.Println("Não foi possível criar a ordem de pagamento:", err)
		return
	}
	// cria a lista de beneficiários (motoristas) para o escrow, com os valores correspondentes a cada trecho.
	beneficiarios := make([]ledger.Beneficiario, 0, len(itinerario.Trechos))
	for _, trecho := range itinerario.Trechos {
		// verifica se o motorista possui carteira no ledger, caso contrário não é possível realizar a reserva.
		if trecho.MotoristaCarteiraID == "" {
			fmt.Printf("O motorista %s ainda não possui carteira no ledger.\n", trecho.Motorista)
			return
		}
		// cria o código de embarque para o trecho, que será usado para validar a viagem no momento do embarque.
		// o código de embarque é gerado a partir da chave criptográfica do passageiro, do ID do escrow, do ID da empresa e do ID da carona.
		codigo := ledger.CodigoEmbarque(conexao.Identidade.Chaves, escrowID, trecho.EmpresaID, trecho.CaronaID)
		// adiciona o beneficiário (motorista) à lista de beneficiários do escrow, com o valor correspondente ao trecho e o código de embarque.
		beneficiarios = append(beneficiarios, ledger.Beneficiario{CarteiraID: trecho.MotoristaCarteiraID, Valor: int64(trecho.PrecoCentavos), EmpresaID: trecho.EmpresaID, TrechoID: fmt.Sprintf("%s/%d", trecho.CaronaID, trecho.Indice), HashEmbarque: ledger.HashCodigoEmbarque(codigo)})
	}
	comando, err := ledger.NovoComandoAssinado(ledger.OperacaoBloquearEscrow, conexao.CarteiraID, conexao.NonceLedger+1, ledger.DadosBloquearEscrow{EscrowID: escrowID, ItinerarioID: itinerario.ID, PassageiroID: conexao.CarteiraID, Beneficiarios: beneficiarios, EmpresaPagadora: conexao.EmpresaID, PrimeiraSaida: &itinerario.Trechos[0].Saida}, conexao.Identidade.Chaves)
	if err != nil {
		fmt.Println("Não foi possível assinar o pagamento:", err)
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoConfirmarReserva, comum.ConfirmarReservaDados{ID: itinerario.ID, Escrow: comando})
	if !mostrarErro(resposta, err) {
		return
	}
	// incrementa o nonce do ledger, pois a operação foi realizada com sucesso.
	conexao.NonceLedger++
	reserva, err := comum.LerDados[comum.Reserva](resposta)
	if err != nil {
		fmt.Println("Resposta do servidor inválida:", err)
		return
	}
	fmt.Printf("\nReserva %s confirmada!\n", reserva.ID)
	fmt.Printf("%s -> %s | %s | %s\n",
		reserva.Itinerario.Origem, reserva.Itinerario.Destino,
		terminal.FormatarData(reserva.Itinerario.Data), terminal.FormatarDinheiro(reserva.Itinerario.PrecoCentavos))
	fmt.Printf("Vagas restantes: %d\n", reserva.Itinerario.Vagas)
	fmt.Println("Veja seus códigos de embarque em Minhas reservas.")
}

func listarReservas(conexao *comum.ConexaoTCP) {
	if !estaLogado(conexao) { //
		return
	}
	reservas, ok := obterReservas(conexao) // envia a requisição de listagem de reservas para o servidor e retorna a lista de reservas do passageiro.
	if !ok {
		return
	}
	if len(reservas) == 0 {
		fmt.Println("Você ainda não possui reservas.")
		return
	}

	for i, reserva := range reservas {
		mostrarReserva(i+1, reserva)
		caronasExibidas := make(map[[2]string]bool)
		for _, trecho := range reserva.Itinerario.Trechos {
			fmt.Printf("     %s -> %s | %s às %s | %s\n",
				trecho.Origem, trecho.Destino, trecho.Saida.Format("02/01/2006"),
				trecho.Saida.Format("15:04"), trecho.CaronaID)
			carona := [2]string{trecho.EmpresaID, trecho.CaronaID}
			if reserva.Status == comum.StatusReservaConfirmada && reserva.ComCodigoEmbarque && conexao.Identidade != nil && !caronasExibidas[carona] {
				codigo := ledger.CodigoEmbarque(conexao.Identidade.Chaves, reserva.EscrowID, trecho.EmpresaID, trecho.CaronaID)
				codigoFormatado := codigo[:4] + "-" + codigo[4:8]
				if len(codigo) == 16 {
					codigoFormatado += "-" + codigo[8:12] + "-" + codigo[12:]
				}
				fmt.Printf("     Código de embarque (%s): %s\n", trecho.EmpresaID, codigoFormatado)
				caronasExibidas[carona] = true
			}
		}
	}
}

func cancelarReserva(conexao *comum.ConexaoTCP) {
	if !estaLogado(conexao) {
		return
	}
	// obtém todas as reservas do passageiro e filtra apenas as confirmadas
	reservas, ok := obterReservas(conexao)
	if !ok {
		return
	}
	// filtra apenas as reservas confirmadas
	ativas := make([]comum.Reserva, 0)
	for _, reserva := range reservas {
		if reserva.Status == comum.StatusReservaConfirmada {
			ativas = append(ativas, reserva)
		}
	}
	if len(ativas) == 0 {
		fmt.Println("Você não possui reservas confirmadas para cancelar.")
		return
	}

	fmt.Println("\n--- Escolha a reserva ---")
	for i, reserva := range ativas {
		mostrarReserva(i+1, reserva)
	}
	// pede para o passageiro escolher uma reserva para cancelar
	escolha := entrada.Opcao("\nEscolha uma reserva (0 para voltar): ", len(ativas))
	if escolha == 0 {
		fmt.Println("Cancelamento desistido.")
		return
	}
	selecionada := ativas[escolha-1]
	confirmacao := strings.ToLower(entrada.Texto("Tem certeza que deseja cancelar? (s/n): "))
	if confirmacao != "s" {
		fmt.Println("Cancelamento desistido.")
		return
	}
	// envia a requisição de cancelamento para o servidor e mostra a resposta
	resposta, err := conexao.Enviar(comum.AcaoCancelarReserva, comum.IDDados{ID: selecionada.ID})
	if mostrarErro(resposta, err) {
		fmt.Println(resposta.Mensagem)
	}
}

// obterReservas envia a requisição de listagem de reservas para o servidor e retorna a lista de reservas do passageiro.
func obterReservas(conexao *comum.ConexaoTCP) ([]comum.Reserva, bool) {
	resposta, err := conexao.Enviar(comum.AcaoListarReservas, nil)
	if !mostrarErro(resposta, err) {
		return nil, false
	}
	reservas, err := comum.LerDados[[]comum.Reserva](resposta)
	if err != nil {
		fmt.Println("Resposta do servidor inválida:", err)
		return nil, false
	}
	return reservas, true
}

func mostrarReserva(numero int, reserva comum.Reserva) {
	fmt.Printf("\n%d) %s | %s\n", numero, reserva.ID, reserva.Status)
	fmt.Printf("   %s -> %s\n", reserva.Itinerario.Origem, reserva.Itinerario.Destino)
	fmt.Printf("   %s | %s | %s\n", terminal.FormatarData(reserva.Itinerario.Data),
		reserva.Itinerario.Trechos[0].Saida.Format("15:04"),
		terminal.FormatarDinheiro(reserva.Itinerario.PrecoCentavos))
}
