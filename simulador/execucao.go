package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"vaijunto/auditoria"
	"vaijunto/comum"
	"vaijunto/ledger"
)

type resultadoOperacao struct {
	Empresa   string
	Usuario   string
	Carteira  string
	EscrowID  string
	Categoria string
	Duracao   time.Duration
	Parcial   bool
	Reserva   *comum.Reserva
	Erro      string
}

type coletor struct {
	mutex      sync.Mutex
	resultados []resultadoOperacao
	falhas     []string
	errosFalha []string
}

func (c *coletor) adicionar(resultado resultadoOperacao) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.resultados = append(c.resultados, resultado)
}

func (c *coletor) registrarFalha(mensagem string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.falhas = append(c.falhas, mensagem)
}

func (c *coletor) registrarErroFalha(mensagem string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.errosFalha = append(c.errosFalha, mensagem)
}

func executarSimulacao(ctx context.Context, config configuracao) (Relatorio, error) {
	alvos, err := config.alvos()
	if err != nil {
		return Relatorio{}, err
	}
	inicio := time.Now()
	coletor := &coletor{}
	ctxCarga, cancelarCarga := context.WithCancel(ctx)
	if config.duracao > 0 {
		ctxCarga, cancelarCarga = context.WithTimeout(ctx, config.duracao)
	}
	defer cancelarCarga()

	fimFalha := make(chan error, 1)
	if config.servicoFalha != "" {
		go func() {
			fimFalha <- injetarFalha(ctxCarga, config, coletor)
		}()
	} else {
		close(fimFalha)
	}

	trabalhos := make(chan int, config.concorrencia*2)
	var grupo sync.WaitGroup
	for i := 0; i < config.concorrencia; i++ {
		grupo.Add(1)
		go func() {
			defer grupo.Done()
			for numero := range trabalhos {
				alvo := alvos[numero%len(alvos)]
				coletor.adicionar(executarPassageiro(ctxCarga, config, alvo, numero))
			}
		}()
	}

	gerarTrabalhos(ctxCarga, config, trabalhos)
	close(trabalhos)
	grupo.Wait()
	cancelarCarga()
	if config.servicoFalha != "" {
		if err := <-fimFalha; err != nil {
			coletor.registrarErroFalha(err.Error())
		}
	}
	fimCarga := time.Now()
	relatorio := montarRelatorio(config, alvos, inicio, fimCarga, coletor)
	if config.esperaRecuperacao > 0 {
		time.Sleep(config.esperaRecuperacao)
	}
	verificarResultado(config, alvos, &relatorio)
	if len(relatorio.Inconsistencias) > 0 {
		return relatorio, errors.New("foram encontradas inconsistências")
	}
	return relatorio, nil
}

func gerarTrabalhos(ctx context.Context, config configuracao, trabalhos chan<- int) {
	if config.duracao > 0 {
		for numero := 0; ; numero++ {
			select {
			case <-ctx.Done():
				return
			case trabalhos <- numero:
			}
		}
	}
	for numero := 0; numero < config.requisicoes; numero++ {
		select {
		case <-ctx.Done():
			return
		case trabalhos <- numero:
		}
	}
}

func executarPassageiro(ctx context.Context, config configuracao, alvo empresaAlvo, numero int) resultadoOperacao {
	inicio := time.Now()
	resultado := resultadoOperacao{Empresa: alvo.ID}
	if err := ctx.Err(); err != nil {
		resultado.Categoria, resultado.Erro = "cancelada", err.Error()
		return resultado
	}
	conexao, err := comum.Conectar(alvo.TCP)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_conexao", err.Error()
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	defer conexao.Fechar()
	_ = conexao.DefinirPrazo(time.Now().Add(15 * time.Second))

	usuarioSim, err := ledger.NovoID("sim-" + config.usuario + "-" + alvo.ID)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_identidade", err.Error()
		return resultado
	}
	identidade, cmdIdentidade, err := comum.NovaIdentidadeCliente(usuarioSim, comum.PerfilPassageiro)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_identidade", err.Error()
		return resultado
	}
	resposta, err := conexao.Enviar(comum.AcaoCadastro, comum.CadastroDados{Nome: "Passageiro Simulado", Usuario: usuarioSim, Senha: config.senha, Perfil: comum.PerfilPassageiro, Identidade: cmdIdentidade})
	if err != nil || !resposta.Sucesso {
		resultado.Categoria, resultado.Erro = "erro_cadastro", mensagemResposta(resposta, err)
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	resposta, err = conexao.Enviar(comum.AcaoLogin, comum.LoginDados{Usuario: usuarioSim, Senha: config.senha})
	if err != nil || !resposta.Sucesso {
		resultado.Categoria, resultado.Erro = "erro_login", mensagemResposta(resposta, err)
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	login, err := comum.LerDados[comum.LoginResposta](resposta)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_protocolo", err.Error()
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	conexao.Token = login.Token
	conexao.CarteiraID = login.CarteiraID
	conexao.NonceLedger = login.NonceLedger
	referenciaRecarga := "rec-" + usuarioSim
	resposta, err = conexao.Enviar(comum.AcaoRecarregarCarteira, comum.RecargaDados{Referencia: referenciaRecarga, ValorCentavos: 1_000_000, MetodoSimulado: "cartao_simulado"})
	if err != nil || !resposta.Sucesso {
		resultado.Categoria, resultado.Erro = "erro_recarga", mensagemResposta(resposta, err)
		resultado.Duracao = time.Since(inicio)
		return resultado
	}

	resposta, err = conexao.Enviar(comum.AcaoBuscarItinerarios, comum.BuscarItinerariosDados{
		Origem: config.origem, Destino: config.destino, Data: config.data,
	})
	if err != nil || !resposta.Sucesso {
		resultado.Categoria, resultado.Erro = "erro_busca", mensagemResposta(resposta, err)
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	busca, err := comum.LerDados[comum.ResultadoBuscaItinerarios](resposta)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_protocolo", err.Error()
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	resultado.Parcial = busca.BuscaParcial
	if len(busca.Itinerarios) == 0 {
		resultado.Categoria = "sem_itinerario"
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	escolhida := busca.Itinerarios[numero%len(busca.Itinerarios)]
	escrowID, err := ledger.NovoIDEscrow()
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_escrow", err.Error()
		return resultado
	}
	beneficiarios := make([]ledger.Beneficiario, 0, len(escolhida.Trechos))
	for _, trecho := range escolhida.Trechos {
		if trecho.MotoristaCarteiraID == "" {
			resultado.Categoria, resultado.Erro = "motorista_sem_carteira", trecho.Motorista
			return resultado
		}
		codigo := ledger.CodigoEmbarque(identidade.Chaves, escrowID, trecho.EmpresaID, trecho.CaronaID)
		beneficiarios = append(beneficiarios, ledger.Beneficiario{CarteiraID: trecho.MotoristaCarteiraID, Valor: int64(trecho.PrecoCentavos), EmpresaID: trecho.EmpresaID, TrechoID: fmt.Sprintf("%s/%d", trecho.CaronaID, trecho.Indice), HashEmbarque: ledger.HashCodigoEmbarque(codigo)})
	}
	cmdEscrow, err := ledger.NovoComandoAssinado(ledger.OperacaoBloquearEscrow, login.CarteiraID, login.NonceLedger+1, ledger.DadosBloquearEscrow{EscrowID: escrowID, ItinerarioID: escolhida.ID, PassageiroID: login.CarteiraID, Beneficiarios: beneficiarios, EmpresaPagadora: login.EmpresaID, PrimeiraSaida: &escolhida.Trechos[0].Saida}, identidade.Chaves)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_assinatura", err.Error()
		return resultado
	}
	resultado.Usuario = usuarioSim
	resultado.Carteira = login.CarteiraID
	resultado.EscrowID = escrowID
	resposta, err = conexao.Enviar(comum.AcaoConfirmarReserva, comum.ConfirmarReservaDados{ID: escolhida.ID, Escrow: cmdEscrow})
	if err != nil || !resposta.Sucesso {
		resultado.Categoria, resultado.Erro = "reserva_recusada", mensagemResposta(resposta, err)
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	reserva, err := comum.LerDados[comum.Reserva](resposta)
	if err != nil {
		resultado.Categoria, resultado.Erro = "erro_protocolo", err.Error()
		resultado.Duracao = time.Since(inicio)
		return resultado
	}
	resultado.Categoria = "reserva_confirmada"
	resultado.Reserva = &reserva
	resultado.Duracao = time.Since(inicio)
	return resultado
}

func mensagemResposta(resposta comum.Resposta, err error) string {
	if err != nil {
		return err.Error()
	}
	return resposta.Mensagem
}

func injetarFalha(ctx context.Context, config configuracao, coletor *coletor) error {
	temporizador := time.NewTimer(config.falhaApos)
	defer temporizador.Stop()
	select {
	case <-ctx.Done():
		return errors.New("a carga terminou antes da injeção de falha")
	case <-temporizador.C:
	}
	if err := executarDockerCompose(config.diretorioCompose, "stop", config.servicoFalha); err != nil {
		return fmt.Errorf("não foi possível interromper %s: %w", config.servicoFalha, err)
	}
	coletor.registrarFalha("serviço " + config.servicoFalha + " interrompido")
	time.Sleep(config.falhaDuracao)
	if err := executarDockerCompose(config.diretorioCompose, "start", config.servicoFalha); err != nil {
		return fmt.Errorf("não foi possível restaurar %s: %w", config.servicoFalha, err)
	}
	coletor.registrarFalha("serviço " + config.servicoFalha + " restaurado")
	return nil
}

func executarDockerCompose(diretorio string, argumentos ...string) error {
	args := append([]string{"compose"}, argumentos...)
	comando := exec.Command("docker", args...)
	comando.Dir = diretorio
	saida, err := comando.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(saida)))
	}
	return nil
}

func verificarResultado(config configuracao, alvos []empresaAlvo, relatorio *Relatorio) {
	for _, erroFalha := range relatorio.ErrosInjecao {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "injeção de falha: "+erroFalha)
	}
	porID := make(map[string]empresaAlvo, len(alvos))
	for _, alvo := range alvos {
		porID[alvo.ID] = alvo
	}
	relatorio.reservasConfirmadas = coletarReservasFinais(config, porID, relatorio)
	relatorio.ReservasConfirmadasFinais = len(relatorio.reservasConfirmadas)
	if len(relatorio.tentativasReserva) == 0 {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "nenhuma tentativa de reserva chegou à etapa de confirmação")
	} else if config.servicoFalha == "" && relatorio.ReservasConfirmadasFinais == 0 {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "a carga sem falha não confirmou nenhuma reserva")
	}
	if config.reservasEsperadas > 0 && relatorio.ReservasConfirmadasFinais != config.reservasEsperadas {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias,
			fmt.Sprintf("esperava %d reservas finais, encontrou %d", config.reservasEsperadas, relatorio.ReservasConfirmadasFinais))
	}
	ocupacao := make(map[string]int)
	for _, reserva := range relatorio.reservasConfirmadas {
		for _, trecho := range reserva.Itinerario.Trechos {
			chave := trecho.EmpresaID + "|" + trecho.CaronaID + "|" + fmt.Sprint(trecho.Indice)
			ocupacao[chave]++
			if ocupacao[chave] > config.capacidadeEsperada {
				relatorio.Inconsistencias = append(relatorio.Inconsistencias,
					fmt.Sprintf("trecho %s excedeu a capacidade: %d > %d", chave, ocupacao[chave], config.capacidadeEsperada))
			}
		}
		if reserva.TransacaoID != "" {
			verificarReservaDistribuida(reserva, porID, relatorio)
		}
	}
	for _, alvo := range alvos {
		resumo, err := consultarJSON[comum.ResumoTransacoesREST](alvo.URLREST + "/api/v1/diagnostics/transactions")
		if err != nil {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias,
				fmt.Sprintf("não foi possível consultar diagnóstico de %s: %v", alvo.ID, err))
			continue
		}
		relatorio.Diagnosticos = append(relatorio.Diagnosticos, resumo)
		if resumo.Preparadas > 0 || resumo.CoordenacoesPendentes > 0 {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias,
				fmt.Sprintf("%s terminou com preparadas=%d e coordenações pendentes=%d",
					alvo.ID, resumo.Preparadas, resumo.CoordenacoesPendentes))
		}
	}
	verificarFinanceiro(alvos, relatorio)
	sort.Strings(relatorio.Inconsistencias)
	relatorio.Aprovado = len(relatorio.Inconsistencias) == 0
}

func verificarFinanceiro(alvos []empresaAlvo, relatorio *Relatorio) {
	fontes := make(map[string]string, len(alvos))
	for _, alvo := range alvos {
		fontes[alvo.ID] = alvo.URLREST
	}
	ctx := context.Background()
	chaves, err := auditoria.ColetarChaves(ctx, fontes)
	if err != nil {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "auditoria do ledger: "+err.Error())
		return
	}
	replicas, estado, err := auditoria.Verificar(ctx, fontes, chaves)
	relatorio.ReplicasLedger = replicas
	if err != nil {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "auditoria do ledger: "+err.Error())
		return
	}
	confirmadas := make(map[string]comum.Reserva, len(relatorio.reservasConfirmadas))
	for _, reserva := range relatorio.reservasConfirmadas {
		confirmadas[reserva.EscrowID] = reserva
	}
	for _, tentativa := range relatorio.tentativasReserva {
		escrow, existe := estado.Escrow(tentativa.EscrowID)
		saldo := estado.Saldo(tentativa.Carteira)
		reserva, confirmada := confirmadas[tentativa.EscrowID]
		if !confirmada {
			if (existe && escrow.Status != ledger.EscrowCancelado) || saldo.Bloqueado != 0 {
				relatorio.Inconsistencias = append(relatorio.Inconsistencias, "créditos comprometidos sem reserva confirmada: "+tentativa.EscrowID)
			}
			continue
		}
		total := int64(reserva.Itinerario.PrecoCentavos)
		if !existe || escrow.Status != ledger.EscrowBloqueado || escrow.ItinerarioID != reserva.Itinerario.ID ||
			escrow.PassageiroID != tentativa.Carteira || escrow.ValorTotal != total || saldo.Bloqueado != total {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "reserva sem bloqueio financeiro correspondente: "+reserva.Itinerario.ID)
			continue
		}
		relatorio.Evidencias = append(relatorio.Evidencias, EvidenciaReserva{reserva.Itinerario.ID, escrow.ID, escrow.PassageiroID, saldo})
		delete(confirmadas, tentativa.EscrowID)
	}
	for _, reserva := range confirmadas {
		relatorio.Inconsistencias = append(relatorio.Inconsistencias, "reserva final sem comprovação financeira: "+reserva.Itinerario.ID)
	}
}

func coletarReservasFinais(config configuracao, alvos map[string]empresaAlvo, relatorio *Relatorio) []comum.Reserva {
	reservas := make([]comum.Reserva, 0)
	for _, tentativa := range relatorio.tentativasReserva {
		alvo := alvos[tentativa.Empresa]
		conexao, err := comum.Conectar(alvo.TCP)
		if err != nil {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias,
				fmt.Sprintf("não foi possível listar reservas de %s: %v", alvo.ID, err))
			continue
		}
		_ = conexao.DefinirPrazo(time.Now().Add(10 * time.Second))
		resposta, err := conexao.Enviar(comum.AcaoLogin, comum.LoginDados{Usuario: tentativa.Usuario, Senha: config.senha})
		if err != nil || !resposta.Sucesso {
			conexao.Fechar()
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "login de auditoria falhou em "+alvo.ID)
			continue
		}
		login, err := comum.LerDados[comum.LoginResposta](resposta)
		if err != nil {
			conexao.Fechar()
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "login de auditoria inválido em "+alvo.ID)
			continue
		}
		conexao.Token = login.Token
		resposta, err = conexao.Enviar(comum.AcaoListarReservas, struct{}{})
		conexao.Fechar()
		if err != nil || !resposta.Sucesso {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "listagem de reservas falhou em "+alvo.ID)
			continue
		}
		lista, err := comum.LerDados[[]comum.Reserva](resposta)
		if err != nil {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "listagem de reservas inválida em "+alvo.ID)
			continue
		}
		confirmada := false
		for _, reserva := range lista {
			if reserva.Status == comum.StatusReservaConfirmada {
				reservas = append(reservas, reserva)
				confirmada = confirmada || (tentativa.Reserva != nil && tentativa.Reserva.ID == reserva.ID)
			}
		}
		if tentativa.Reserva != nil && !confirmada {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, fmt.Sprintf("reserva %s confirmada por %s não apareceu na auditoria", tentativa.Reserva.ID, alvo.ID))
		}
	}
	return reservas
}

func verificarReservaDistribuida(reserva comum.Reserva, alvos map[string]empresaAlvo, relatorio *Relatorio) {
	empresas := make(map[string]bool)
	for _, trecho := range reserva.Itinerario.Trechos {
		empresas[trecho.EmpresaID] = true
	}
	for empresaID := range empresas {
		alvo, ok := alvos[empresaID]
		if !ok {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias, "empresa sem endpoint REST: "+empresaID)
			continue
		}
		url := alvo.URLREST + "/api/v1/reservations/status?transaction_id=" + reserva.TransacaoID
		status, err := consultarJSON[comum.RespostaTransacaoREST](url)
		if err != nil || status.Status != comum.StatusTransacaoConfirmada {
			relatorio.Inconsistencias = append(relatorio.Inconsistencias,
				fmt.Sprintf("reserva %s não está confirmada em %s", reserva.ID, empresaID))
		}
	}
}

func consultarJSON[T any](url string) (T, error) {
	var resultado T
	cliente := &http.Client{Timeout: 3 * time.Second}
	resposta, err := cliente.Get(url)
	if err != nil {
		return resultado, err
	}
	defer resposta.Body.Close()
	if resposta.StatusCode != http.StatusOK {
		return resultado, fmt.Errorf("HTTP %d", resposta.StatusCode)
	}
	if err := json.NewDecoder(resposta.Body).Decode(&resultado); err != nil {
		return resultado, err
	}
	return resultado, nil
}
