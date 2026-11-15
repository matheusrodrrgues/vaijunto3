package main

import (
	"fmt"
	"strings"

	"vaijunto/comum"
	"vaijunto/ledger"
)

func iniciarCorrida(conexao *comum.ConexaoTCP) {
	if conexao.Identidade == nil || conexao.CarteiraID == "" {
		fmt.Println("Faça login com uma identidade criptográfica do ledger.")
		return
	}
	carona, ok := escolherCaronaAtiva(conexao, "Escolha a carona que será iniciada")
	if !ok {
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoListarEmbarques, comum.IDDados{ID: carona.ID})
	if !mostrarErro(resposta, err) {
		return
	}
	elegiveis, err := comum.LerDados[[]ledger.PassageiroCarona](resposta)
	if err != nil {
		fmt.Println("Resposta inválida:", err)
		return
	}

	presentes := make([]ledger.ParticipacaoViagem, 0, len(elegiveis))
	fmt.Println("\n--- Conferência de embarque ---")
	if len(elegiveis) == 0 {
		fmt.Println("Não há passageiros com pagamento bloqueado para esta carona.")
		return
	}
	if len(presentes) == 0 {
		fmt.Println("Nenhum passageiro foi marcado como presente; a corrida não será registrada no ledger.")
		return
	}
	for _, p := range elegiveis {
		confirmacao := strings.ToLower(entrada.Texto(fmt.Sprintf("Passageiro %s compareceu? (s/n): ", p.PassageiroID)))
		if confirmacao == "s" {
			presentes = append(presentes, ledger.ParticipacaoViagem{ItinerarioID: p.ItinerarioID, PassageiroID: p.PassageiroID, EscrowID: p.EscrowID})
		}
	}
	if strings.ToLower(entrada.Texto(fmt.Sprintf("Iniciar a corrida com %d passageiro(s) presente(s)? (s/n): ", len(presentes)))) != "s" {
		fmt.Println("Operação cancelada.")
		return
	}
	viagemID, err := ledger.NovoID("trip")
	if err != nil {
		fmt.Println("Não foi possível criar o registro da viagem:", err)
		return
	}
	dados := ledger.DadosRegistrarViagem{ViagemID: viagemID, EmpresaID: carona.EmpresaID, CaronaID: carona.ID, Participacoes: presentes}
	comando, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarViagem, conexao.CarteiraID, conexao.NonceLedger+1, dados, conexao.Identidade.Chaves)
	if err != nil {
		fmt.Println("Não foi possível assinar o registro:", err)
		return
	}
	resposta, err = conexao.Enviar(comum.AcaoIniciarCorrida, comum.IniciarCorridaDados{CaronaID: carona.ID, Evento: comando})
	if !mostrarErro(resposta, err) {
		return
	}
	conexao.NonceLedger++
	resultado, err := comum.LerDados[comum.IniciarCorridaResposta](resposta)
	if err != nil {
		fmt.Println(resposta.Mensagem)
		return
	}
	fmt.Printf("Corrida iniciada. Presentes: %d | pagamentos liberados: %d\n", resultado.Presentes, resultado.PagamentosFeitos)
}
