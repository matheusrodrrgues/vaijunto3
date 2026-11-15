package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"vaijunto/comum"
)

// estadoArquivo guarda o que precisa voltar depois de reiniciar o servidor.
// Caronas e reservas ficam juntas para não salvar uma sem as vagas da outra.
// Login e buscas ficam de fora: ao voltar, o cliente entra e pesquisa novamente.
type estadoArquivo struct {
	EmpresaID              string                       `json:"empresa_id"`
	ProximaCarona          int                          `json:"proxima_carona"`
	ProximaReserva         int                          `json:"proxima_reserva"`
	Caronas                []comum.Carona               `json:"caronas"`
	Reservas               []comum.Reserva              `json:"reservas"`
	Transacoes             []transacaoParticipante      `json:"transacoes,omitempty"`
	Coordenacoes           []transacaoCoordenador       `json:"coordenacoes,omitempty"`
	CancelamentosPendentes []cancelamentoCaronaPendente `json:"cancelamentos_pendentes,omitempty"`
}

// NovoEstadoComArquivos cria um estado de servidor com os arquivos de usuários e estado especificados, carregando os dados existentes se disponíveis.
func NovoEstadoComArquivos(arquivoUsuarios, arquivoEstado string) (*Estado, error) {
	return NovoEstadoEmpresaComArquivos(empresaPadraoID, empresaPadraoNome, arquivoUsuarios, arquivoEstado)
}

// NovoEstadoEmpresaComArquivos cria um estado de servidor para uma empresa específica, carregando os arquivos de usuários e estado fornecidos.
func NovoEstadoEmpresaComArquivos(empresaID, empresaNome, arquivoUsuarios, arquivoEstado string) (*Estado, error) {
	estado, err := novoEstadoEmpresaComArquivo(empresaID, empresaNome, arquivoUsuarios)
	if err != nil {
		return nil, err
	}
	estado.arquivoEstado = arquivoEstado
	if err := estado.carregarEstado(); err != nil {
		return nil, err
	}
	if err := estado.recuperarTransacoesPreparadas(); err != nil {
		return nil, err
	}
	return estado, nil
}

// novoEstadoEmpresaComArquivo cria um estado de servidor para uma empresa específica, carregando o arquivo de usuários fornecido.
func (e *Estado) carregarEstado() error {
	if e.arquivoEstado == "" {
		return nil
	}
	conteudo, err := os.ReadFile(e.arquivoEstado)
	// Na primeira execução o arquivo ainda não existe. Um arquivo existente
	// com JSON inválido, por outro lado, gera erro em vez de ser apagado.
	if errors.Is(err, os.ErrNotExist) {
		return e.salvarEstadoSemLock()
	}
	if err != nil {
		return err
	}

	var salvo estadoArquivo
	if err := json.Unmarshal(conteudo, &salvo); err != nil {
		return err
	}
	if salvo.EmpresaID != "" && salvo.EmpresaID != e.empresaID {
		return fmt.Errorf("estado pertence à empresa %q, não à empresa %q", salvo.EmpresaID, e.empresaID)
	}

	e.caronas = make(map[string]*comum.Carona)
	for i := range salvo.Caronas {
		carona := salvo.Caronas[i]
		if carona.EmpresaID == "" {
			carona.EmpresaID = e.empresaID
		}
		if carona.EmpresaID != e.empresaID {
			return fmt.Errorf("carona %s pertence à empresa %q", carona.ID, carona.EmpresaID)
		}
		e.caronas[carona.ID] = &carona
	}
	e.reservas = make(map[string]*comum.Reserva) // Prepara o mapa de reservas para armazenar as reservas carregadas do arquivo de estado.
	for i := range salvo.Reservas {
		reserva := salvo.Reservas[i]
		e.reservas[reserva.ID] = &reserva
	}
	e.transacoes = make(map[string]*transacaoParticipante)
	for i := range salvo.Transacoes {
		transacao := salvo.Transacoes[i]
		e.transacoes[transacao.ID] = &transacao
	}
	e.coordenacoes = make(map[string]*transacaoCoordenador)
	for i := range salvo.Coordenacoes {
		coordenacao := salvo.Coordenacoes[i]
		e.coordenacoes[coordenacao.ID] = &coordenacao
	}
	e.cancelamentosPendentes = make(map[string]*cancelamentoCaronaPendente)
	for i := range salvo.CancelamentosPendentes {
		cancelamento := salvo.CancelamentosPendentes[i]
		e.cancelamentosPendentes[cancelamento.TransacaoID] = &cancelamento
	}
	e.proximaCarona = salvo.ProximaCarona
	e.proximaReserva = salvo.ProximaReserva
	return nil
}

// salvarEstadoSemLock usa a trava de quem chamou; não tenta travá-la de novo.
// Na inicialização também pode ser usada, antes de aceitar qualquer cliente.
func (e *Estado) salvarEstadoSemLock() error {
	if e.arquivoEstado == "" {
		return nil
	}
	// Cria uma estrutura de estadoArquivo para salvar o estado atual do servidor, incluindo caronas, reservas, transações e coordenacoes.
	salvo := estadoArquivo{
		EmpresaID:     e.empresaID,
		ProximaCarona: e.proximaCarona, ProximaReserva: e.proximaReserva,
		Caronas:                make([]comum.Carona, 0, len(e.caronas)),
		Reservas:               make([]comum.Reserva, 0, len(e.reservas)),
		Transacoes:             make([]transacaoParticipante, 0, len(e.transacoes)),
		Coordenacoes:           make([]transacaoCoordenador, 0, len(e.coordenacoes)),
		CancelamentosPendentes: make([]cancelamentoCaronaPendente, 0, len(e.cancelamentosPendentes)),
	}
	for _, carona := range e.caronas {
		salvo.Caronas = append(salvo.Caronas, copiarCarona(carona))
	}
	for _, reserva := range e.reservas {
		salvo.Reservas = append(salvo.Reservas, *reserva)
	}
	for _, transacao := range e.transacoes {
		salvo.Transacoes = append(salvo.Transacoes, *transacao)
	}
	for _, coordenacao := range e.coordenacoes {
		salvo.Coordenacoes = append(salvo.Coordenacoes, *coordenacao)
	}
	for _, cancelamento := range e.cancelamentosPendentes {
		salvo.CancelamentosPendentes = append(salvo.CancelamentosPendentes, *cancelamento)
	}
	sort.Slice(salvo.Caronas, func(i, j int) bool { return salvo.Caronas[i].ID < salvo.Caronas[j].ID })
	sort.Slice(salvo.Reservas, func(i, j int) bool { return salvo.Reservas[i].ID < salvo.Reservas[j].ID })
	sort.Slice(salvo.Transacoes, func(i, j int) bool { return salvo.Transacoes[i].ID < salvo.Transacoes[j].ID })
	sort.Slice(salvo.Coordenacoes, func(i, j int) bool { return salvo.Coordenacoes[i].ID < salvo.Coordenacoes[j].ID })
	sort.Slice(salvo.CancelamentosPendentes, func(i, j int) bool {
		return salvo.CancelamentosPendentes[i].TransacaoID < salvo.CancelamentosPendentes[j].TransacaoID
	})

	conteudo, err := json.MarshalIndent(salvo, "", "  ")
	if err != nil {
		return err
	}
	return escreverJSONSeguro(e.arquivoEstado, append(conteudo, '\n'))
}

// escreverJSONSeguro termina a escrita temporária antes de trocar o arquivo.
// Isso reduz o risco de JSON incompleto, mas a substituição abaixo ainda tem
// uma janela de perda se o processo parar entre remover e renomear.
func escreverJSONSeguro(caminho string, conteudo []byte) error {
	pasta := filepath.Dir(caminho)
	if err := os.MkdirAll(pasta, 0755); err != nil {
		return err
	}
	temporario, err := os.CreateTemp(pasta, ".vaijunto-*.tmp")
	if err != nil {
		return err
	}
	nomeTemporario := temporario.Name()
	defer os.Remove(nomeTemporario)

	if err := temporario.Chmod(0600); err != nil {
		temporario.Close()
		return err
	}
	if _, err := temporario.Write(conteudo); err != nil {
		temporario.Close()
		return err
	}
	if err := temporario.Sync(); err != nil {
		temporario.Close()
		return err
	}
	if err := temporario.Close(); err != nil {
		return err
	}

	backup := caminho + ".bak"
	_ = os.Remove(backup)
	if _, err := os.Stat(caminho); err == nil {
		if err := os.Rename(caminho, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(nomeTemporario, caminho); err != nil {
		_ = os.Rename(backup, caminho)
		return err
	}
	_ = os.Remove(backup)
	return nil
}
