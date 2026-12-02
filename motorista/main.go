package main

import (
	"fmt"
	"os"

	"vaijunto/comum"
	"vaijunto/terminal"
)

var entrada = terminal.NovaEntrada(os.Stdin)

func main() {
	conexao, err := comum.Conectar(enderecoServidor())
	if err != nil {
		fmt.Println("Não foi possível conectar ao servidor:", err)
		fmt.Println("Confira se o servidor está ligado e se VAIJUNTO_SERVER está correto.")
		return
	}
	defer conexao.Fechar()

	fmt.Println("Conectado ao servidor", enderecoServidor())
	for {
		mostrarMenu(conexao)
		switch entrada.Texto("Escolha uma opção: ") {
		case "1":
			if conexao.Token == "" {
				fazerLogin(conexao)
			} else {
				sairDaConta(conexao)
			}
		case "2":
			if conexao.Token == "" {
				fazerCadastro(conexao)
			} else {
				publicarCarona(conexao)
			}
		case "3":
			listarCaronas(conexao)
		case "4":
			listarPassageiros(conexao)
		case "5":
			iniciarCorrida(conexao)
		case "6":
			cancelarCarona(conexao)
		case "7":
			consultarCarteira(conexao)
		case "8":
			consultarMinhaReputacao(conexao)
		case "9":
			concluirCorrida(conexao)
		case "0":
			fmt.Println("Cliente motorista encerrado.")
			return
		default:
			fmt.Println("Opção inválida.")
		}
		entrada.Pausa()
	}
}
