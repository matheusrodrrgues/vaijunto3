package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"vaijunto/comum"
	"vaijunto/ledger"
)

// CENTRAL DOS ENDPOINTS DA API REST
type APIREST struct {
	configuracao ConfiguracaoServidor
	cliente      *ClienteRESTConsorcio
	estado       *Estado
}

// NovaAPIREST cria um manipulador HTTP que atende a API REST da empresa.
func NovaAPIREST(configuracao ConfiguracaoServidor, estado *Estado) http.Handler {
	api := &APIREST{
		configuracao: configuracao,
		cliente:      NovoClienteRESTConsorcio(configuracao.TimeoutREST),
		estado:       estado,
	}
	// O http.ServeMux é um roteador simples que direciona as requisições para os manipuladores corretos com base no caminho da URL.
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", api.saudeEmpresa) // Adiciona o manipulador para a rota de saúde da empresa, que retorna informações sobre o status da empresa.
	mux.HandleFunc("/api/v1/consortium/health", api.saudeConsorcio)
	mux.HandleFunc("/api/v1/rides/search", api.buscarTrechos)
	mux.HandleFunc("/api/v1/reservations/prepare", api.prepararReserva)
	mux.HandleFunc("/api/v1/reservations/commit", api.confirmarReserva)
	mux.HandleFunc("/api/v1/reservations/abort", api.abortarReserva)
	mux.HandleFunc("/api/v1/reservations/invalidate", api.invalidarReserva)
	mux.HandleFunc("/api/v1/reservations/status", api.consultarReserva)
	mux.HandleFunc("/api/v1/diagnostics/transactions", api.resumoTransacoes)
	mux.HandleFunc("/api/v1/ledger/prepare", api.prepararLedger)
	mux.HandleFunc("/api/v1/ledger/key", api.chavePublicaLedger)
	mux.HandleFunc("/api/v1/ledger/commit", api.confirmarLedger)
	mux.HandleFunc("/api/v1/ledger/abort", api.abortarLedger)
	mux.HandleFunc("/api/v1/ledger/records", api.registrosLedger)
	mux.HandleFunc("/api/v1/ledger/audit", api.auditoriaLedger)
	mux.HandleFunc("/api/v1/ledger/settlements", api.acertosMensais)
	mux.HandleFunc("/api/v1/ledger/balance", api.saldoLedger)
	mux.HandleFunc("/api/v1/ledger/reputation", api.reputacaoLedger)
	mux.HandleFunc("/", recursoRESTNaoEncontrado)
	return metadadosRequisicaoREST(mux)
}

func (a *APIREST) prepararLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	var comando ledger.Comando
	if err := lerJSONREST(r, &comando); err != nil {
		escreverErroREST(w, http.StatusBadRequest, "comando_invalido", err.Error())
		return
	}
	if !validarChaveIdempotencia(w, r, comando.ID) {
		return
	}
	resposta, err := a.estado.ledger.prepararVoto(comando)
	if err != nil {
		escreverErroREST(w, http.StatusConflict, "ledger_preparacao_recusada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func (a *APIREST) chavePublicaLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	escreverJSON(w, http.StatusOK, chaveLedger{EmpresaID: a.configuracao.EmpresaID, Publica: a.estado.ledger.chaves.Publica})
}

func (a *APIREST) confirmarLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	var registro ledger.Registro
	if err := lerJSONREST(r, &registro); err != nil || registro.Comando.ID == "" {
		escreverErroREST(w, http.StatusBadRequest, "comando_invalido", "registro certificado é obrigatório")
		return
	}
	if !validarChaveIdempotencia(w, r, registro.Comando.ID) {
		return
	}
	if err := a.estado.ledger.receberCertificado(registro); err != nil {
		escreverErroREST(w, http.StatusConflict, "ledger_confirmacao_recusada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, respostaLedger{EmpresaID: a.configuracao.EmpresaID, Status: "confirmada", Registro: registro})
}

func (a *APIREST) abortarLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	var dados identificarComandoLedger
	if err := lerJSONREST(r, &dados); err != nil || dados.ID == "" {
		escreverErroREST(w, http.StatusBadRequest, "comando_invalido", "id é obrigatório")
		return
	}
	if !validarChaveIdempotencia(w, r, dados.ID) {
		return
	}
	if err := a.estado.ledger.store.Abortar(dados.ID); err != nil {
		escreverErroREST(w, http.StatusConflict, "ledger_aborto_recusado", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, respostaLedger{EmpresaID: a.configuracao.EmpresaID, Status: "abortada"})
}

func (a *APIREST) registrosLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	escreverJSON(w, http.StatusOK, a.estado.ledger.store.Registros())
}

func (a *APIREST) auditoriaLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	escreverJSON(w, http.StatusOK, a.estado.ledger.Resumo())
}

func (a *APIREST) saldoLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	carteira := strings.TrimSpace(r.URL.Query().Get("wallet"))
	if carteira == "" {
		escreverErroREST(w, http.StatusBadRequest, "carteira_obrigatoria", "wallet é obrigatório")
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"carteira_id": carteira, "saldo": a.estado.ledger.store.Saldo(carteira)})
}

func (a *APIREST) acertosMensais(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	mes := r.URL.Query().Get("month")
	if _, err := time.Parse("2006-01", mes); err != nil {
		escreverErroREST(w, http.StatusBadRequest, "mes_invalido", "informe month=AAAA-MM")
		return
	}
	repasses := a.estado.ledger.store.Repasses(mes)
	liquido := make(map[string]int64)
	for _, repasse := range repasses {
		if repasse.EmpresaPagadora != repasse.EmpresaMotorista {
			liquido[repasse.EmpresaPagadora] -= repasse.Valor
			liquido[repasse.EmpresaMotorista] += repasse.Valor
		}
	}
	escreverJSON(w, http.StatusOK, map[string]any{"mes_utc": mes, "repasses": repasses, "saldo_a_compensar": liquido})
}

func (a *APIREST) reputacaoLedger(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	if a.estado.ledger == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "ledger_indisponivel", "ledger não configurado")
		return
	}
	alvo := strings.TrimSpace(r.URL.Query().Get("user"))
	if alvo == "" {
		escreverErroREST(w, http.StatusBadRequest, "usuario_obrigatorio", "user é obrigatório")
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"usuario_id": alvo, "eventos": a.estado.ledger.store.Reputacao(alvo)})
}

func (a *APIREST) resumoTransacoes(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	escreverJSON(w, http.StatusOK, a.estado.ResumoTransacoes())
}

func (a *APIREST) prepararReserva(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	var dados comum.PrepararReservaREST
	if err := lerJSONREST(r, &dados); err != nil {
		escreverErroREST(w, http.StatusBadRequest, "requisicao_invalida", err.Error())
		return
	}
	if !validarChaveIdempotencia(w, r, dados.TransacaoID) {
		return
	}
	resposta, err := a.estado.PrepararTransacao(dados)
	if err != nil {
		escreverErroREST(w, http.StatusConflict, "preparacao_recusada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func (a *APIREST) confirmarReserva(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	dados, ok := lerIdentificacaoTransacao(w, r)
	if !ok {
		return
	}
	if !validarChaveIdempotencia(w, r, dados.TransacaoID) {
		return
	}
	resposta, err := a.estado.ConfirmarTransacao(dados.TransacaoID)
	if err != nil {
		escreverErroREST(w, http.StatusConflict, "confirmacao_recusada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func (a *APIREST) abortarReserva(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	dados, ok := lerIdentificacaoTransacao(w, r)
	if !ok {
		return
	}
	if !validarChaveIdempotencia(w, r, dados.TransacaoID) {
		return
	}
	resposta, err := a.estado.AbortarTransacao(dados.TransacaoID)
	if err != nil {
		escreverErroREST(w, http.StatusConflict, "cancelamento_recusado", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func (a *APIREST) invalidarReserva(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodPost) {
		return
	}
	var dados comum.InvalidarReservaREST
	if err := lerJSONREST(r, &dados); err != nil {
		escreverErroREST(w, http.StatusBadRequest, "requisicao_invalida", err.Error())
		return
	}
	if !validarChaveIdempotencia(w, r, dados.TransacaoID) {
		return
	}
	resposta, err := a.estado.InvalidarReservaDistribuida(dados)
	if err != nil {
		escreverErroREST(w, http.StatusConflict, "invalidacao_recusada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func (a *APIREST) consultarReserva(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	transacaoID := strings.TrimSpace(r.URL.Query().Get("transaction_id"))
	if transacaoID == "" {
		escreverErroREST(w, http.StatusBadRequest, "requisicao_invalida", "transaction_id é obrigatório")
		return
	}
	resposta, err := a.estado.ConsultarTransacao(transacaoID)
	if err != nil {
		escreverErroREST(w, http.StatusNotFound, "transacao_nao_encontrada", err.Error())
		return
	}
	escreverJSON(w, http.StatusOK, resposta)
}

func lerIdentificacaoTransacao(w http.ResponseWriter, r *http.Request) (comum.IdentificarTransacaoREST, bool) {
	var dados comum.IdentificarTransacaoREST
	if err := lerJSONREST(r, &dados); err != nil || strings.TrimSpace(dados.TransacaoID) == "" {
		mensagem := "transacao_id é obrigatório"
		if err != nil {
			mensagem = err.Error()
		}
		escreverErroREST(w, http.StatusBadRequest, "requisicao_invalida", mensagem)
		return dados, false
	}
	return dados, true
}

// validarChaveIdempotencia valida se a chave de idempotência é válida.
func validarChaveIdempotencia(w http.ResponseWriter, r *http.Request, transacaoID string) bool {
	chave := strings.TrimSpace(r.Header.Get(comum.CabecalhoIdempotencia))
	if chave == "" {
		escreverErroREST(w, http.StatusBadRequest, "idempotencia_obrigatoria", "Idempotency-Key é obrigatório")
		return false
	}
	if chave != strings.TrimSpace(transacaoID) {
		escreverErroREST(w, http.StatusConflict, "idempotencia_invalida", "Idempotency-Key deve ser igual ao transacao_id")
		return false
	}
	return true
}

func lerJSONREST(r *http.Request, destino any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, limiteRespostaREST))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destino); err != nil {
		return fmt.Errorf("JSON inválido: %w", err)
	}
	return nil
}

func (a *APIREST) buscarTrechos(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	data := strings.TrimSpace(r.URL.Query().Get("date"))
	if data != "" {
		if _, err := time.ParseInLocation("2006-01-02", data, time.Local); err != nil {
			escreverErroREST(w, http.StatusBadRequest, "data_invalida", "date deve estar no formato AAAA-MM-DD")
			return
		}
	}
	if a.estado == nil {
		escreverErroREST(w, http.StatusServiceUnavailable, "estado_indisponivel", "estado da empresa indisponível")
		return
	}
	escreverJSON(w, http.StatusOK, comum.RespostaBuscaTrechosREST{
		EmpresaID: a.configuracao.EmpresaID,
		Trechos:   a.estado.ListarTrechosDisponiveisREST(data),
	})
}

func (a *APIREST) saudeEmpresa(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}
	escreverJSON(w, http.StatusOK, comum.SaudeEmpresa{
		EmpresaID:   a.configuracao.EmpresaID,
		EmpresaNome: a.configuracao.EmpresaNome,
		Status:      comum.StatusEmpresaOnline,
	})
}

func (a *APIREST) saudeConsorcio(w http.ResponseWriter, r *http.Request) {
	if !permitirMetodo(w, r, http.MethodGet) {
		return
	}

	pares := a.cliente.ConsultarPares(r.Context(), a.configuracao.Pares)
	escreverJSON(w, http.StatusOK, comum.SaudeConsorcio{
		EmpresaID: a.configuracao.EmpresaID,
		Status:    comum.StatusEmpresaOnline,
		Pares:     pares,
	})
}

func recursoRESTNaoEncontrado(w http.ResponseWriter, _ *http.Request) {
	escreverErroREST(w, http.StatusNotFound, "recurso_nao_encontrado", "recurso REST não encontrado")
}

func permitirMetodo(w http.ResponseWriter, r *http.Request, permitido string) bool {
	if r.Method == permitido {
		return true
	}
	w.Header().Set("Allow", permitido)
	escreverErroREST(w, http.StatusMethodNotAllowed, "metodo_nao_permitido", "método HTTP não permitido")
	return false
}

func escreverJSON(w http.ResponseWriter, status int, valor any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(valor); err != nil {
		registrarTecnico("REST_RESPOSTA_JSON_FALHOU erro=%q", err.Error())
	}
}

func escreverErroREST(w http.ResponseWriter, status int, codigo, mensagem string) {
	escreverJSON(w, status, comum.RespostaErroREST{
		Erro: comum.ErroREST{Codigo: codigo, Mensagem: mensagem},
	})
}

func metadadosRequisicaoREST(proximo http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := strings.TrimSpace(r.Header.Get(comum.CabecalhoRequestID))
		if requestID == "" || len(requestID) > 128 {
			requestID = novoIDRequisicaoHTTP()
		}
		w.Header().Set(comum.CabecalhoRequestID, requestID)
		proximo.ServeHTTP(w, r)
	})
}

var contadorRequestID atomic.Uint64

func novoIDRequisicaoHTTP() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err == nil {
		return "req-" + hex.EncodeToString(bytes)
	}
	return fmt.Sprintf("req-%d-%d", time.Now().UnixNano(), contadorRequestID.Add(1))
}

func novoServidorHTTP(configuracao ConfiguracaoServidor, estado *Estado) *http.Server {
	return &http.Server{
		Handler:           NovaAPIREST(configuracao, estado),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
