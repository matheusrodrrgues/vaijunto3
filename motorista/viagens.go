package main

import (
	"fmt"
	"sort"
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
		fmt.Println("Não há reservas com código de embarque para esta carona.")
		return
	}
	porCodigo := make(map[string]ledger.PassageiroCarona, len(elegiveis))
	for _, p := range elegiveis {
		porCodigo[p.HashEmbarque] = p
	}
	for len(presentes) < len(elegiveis) {
		codigo := entrada.Texto("Código do passageiro (Enter para finalizar): ")
		codigo = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(codigo), "-", ""))
		if codigo == "" {
			break
		}
		hash := ledger.HashCodigoEmbarque(codigo)
		p, ok := porCodigo[hash]
		if !ok {
			fmt.Println("Código inválido para esta corrida ou já digitado.")
			continue
		}
		delete(porCodigo, hash)
		presentes = append(presentes, ledger.ParticipacaoViagem{ItinerarioID: p.ItinerarioID, PassageiroID: p.PassageiroID, EscrowID: p.EscrowID, CodigoEmbarque: codigo})
		fmt.Println("Embarque conferido.")
	}
	ausentes := make([]string, 0, len(porCodigo))
	for _, p := range porCodigo {
		ausentes = append(ausentes, p.EscrowID)
	}
	sort.Strings(ausentes)
	if strings.ToLower(entrada.Texto(fmt.Sprintf("Registrar %d presente(s) e %d ausência(s) e iniciar a corrida? (s/n): ", len(presentes), len(ausentes)))) != "s" {
		fmt.Println("Operação cancelada.")
		return
	}
	viagemID, err := ledger.NovoID("trip")
	if err != nil {
		fmt.Println("Não foi possível criar o registro da viagem:", err)
		return
	}
	dados := ledger.DadosRegistrarViagem{ViagemID: viagemID, EmpresaID: carona.EmpresaID, CaronaID: carona.ID, Participacoes: presentes, Ausentes: ausentes, ConferirEmbarques: true}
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
	fmt.Printf("Corrida iniciada. Presentes: %d. Use “Concluir corrida” ao chegar ao destino.\n", resultado.Presentes)
}

func concluirCorrida(conexao *comum.ConexaoTCP) {
	if conexao.Identidade == nil {
		fmt.Println("Faça login com uma identidade do ledger.")
		return
	}
	carona, ok := escolherCaronaAtiva(conexao, "Escolha a carona para concluir")
	if !ok || strings.ToLower(entrada.Texto("Confirmar chegada ao destino? (s/n): ")) != "s" {
		return
	}
	dados := ledger.DadosConcluirCarona{EmpresaID: carona.EmpresaID, CaronaID: carona.ID}
	cmd, err := ledger.NovoComandoAssinado(ledger.OperacaoConcluirCarona, conexao.CarteiraID, conexao.NonceLedger+1, dados, conexao.Identidade.Chaves)
	if err != nil {
		fmt.Println(err)
		return
	}
	resp, err := conexao.Enviar(comum.AcaoConcluirCorrida, comum.IniciarCorridaDados{CaronaID: carona.ID, Evento: cmd})
	if mostrarErro(resp, err) {
		conexao.NonceLedger++
		fmt.Println(resp.Mensagem)
	}
}
