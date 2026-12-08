package main

import (
	"fmt"

	"vaijunto/comum"
	"vaijunto/ledger"
	"vaijunto/terminal"
)

func consultarCarteira(conexao *comum.ConexaoTCP) {
	if conexao.Token == "" {
		fmt.Println("Faça login antes de continuar.")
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
	fmt.Println("Saldo bloqueado:", terminal.FormatarDinheiro(int(saldo.Bloqueado)))
	fmt.Println("ID da carteira:", saldo.CarteiraID)
}

func consultarMinhaReputacao(conexao *comum.ConexaoTCP) {
	if conexao.Token == "" || conexao.CarteiraID == "" {
		fmt.Println("Faça login com uma identidade do ledger.")
		return
	}
	resposta, err := conexao.Enviar(comum.AcaoConsultarReputacao, comum.ReputacaoConsulta{UsuarioID: conexao.CarteiraID})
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
