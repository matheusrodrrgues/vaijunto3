package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"vaijunto/ledger"
)

const duracaoPreparacaoLedger = 20 * time.Second

type LedgerDistribuido struct {
	mu          sync.Mutex
	empresa     string
	noID        string
	chaves      ledger.ParDeChaves
	store       *ledger.Store
	pares       []EmpresaRemota
	cliente     *http.Client
	chavesPares sync.Map
}

type respostaLedger struct {
	EmpresaID string          `json:"empresa_id"`
	Status    string          `json:"status"`
	Registro  ledger.Registro `json:"registro,omitempty"`
	Erro      string          `json:"erro,omitempty"`
	Voto      string          `json:"voto,omitempty"`
}

type chaveLedger struct {
	EmpresaID string `json:"empresa_id"`
	Publica   string `json:"publica"`
}

type identificarComandoLedger struct {
	ID string `json:"id"`
}

type resumoLedger struct {
	EmpresaID string                   `json:"empresa_id"`
	Registros int                      `json:"registros"`
	Auditoria string                   `json:"auditoria"`
	Saldos    map[string]ledger.Saldo  `json:"saldos,omitempty"`
	Escrows   map[string]ledger.Escrow `json:"escrows,omitempty"`
	Viagens   []ledger.EventoViagem    `json:"viagens,omitempty"`
}

// NovoLedgerDistribuido cria um ledger distribuído, com identidade própria e pares remotos.
func NovoLedgerDistribuido(cfg ConfiguracaoServidor) (*LedgerDistribuido, error) {
	chaves, err := carregarOuCriarChavesNo(cfg.ArquivoChaveNo)
	if err != nil {
		return nil, err
	}
	emissores := map[string]string{"node:" + cfg.EmpresaID: ""}
	for _, par := range cfg.Pares {
		emissores["node:"+par.ID] = ""
	}
	store, err := ledger.Abrir(cfg.ArquivoLedger, emissores)
	if err != nil {
		return nil, err
	}
	return &LedgerDistribuido{
		empresa: cfg.EmpresaID,
		noID:    "node:" + cfg.EmpresaID,
		chaves:  chaves,
		store:   store,
		pares:   append([]EmpresaRemota(nil), cfg.Pares...),
		cliente: &http.Client{Timeout: cfg.TimeoutREST},
	}, nil
}

func carregarOuCriarChavesNo(caminho string) (ledger.ParDeChaves, error) {
	// Se o arquivo de chave do nó existir, carrega-o. Caso contrário, gera um novo par de chaves e salva no arquivo.
	brutos, err := os.ReadFile(caminho)
	if err == nil {
		var chaves ledger.ParDeChaves
		if json.Unmarshal(brutos, &chaves) != nil || chaves.Publica == "" || chaves.Privada == "" {
			return ledger.ParDeChaves{}, errors.New("arquivo da chave do nó é inválido")
		}
		return chaves, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return ledger.ParDeChaves{}, err
	}
	chaves, err := ledger.GerarParDeChaves()
	if err != nil {
		return ledger.ParDeChaves{}, err
	}
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return ledger.ParDeChaves{}, err
	}
	brutos, _ = json.MarshalIndent(chaves, "", "  ")
	if err := os.WriteFile(caminho, brutos, 0o600); err != nil {
		return ledger.ParDeChaves{}, err
	}
	return chaves, nil
}

func (l *LedgerDistribuido) Iniciar(ctx context.Context) {
	// Inicia a sincronização periódica do ledger distribuído, garantindo que o nó tenha identidade registrada.
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			l.sincronizar()
			l.garantirIdentidadeNo()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// garantirIdentidadeNo garante que o nó tenha sua identidade registrada no ledger.
func (l *LedgerDistribuido) garantirIdentidadeNo() {
	if _, existe := l.store.Identidade(l.noID); existe {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, existe := l.store.Identidade(l.noID); existe {
		return
	}
	cmd, err := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarIdentidade, l.noID, l.store.Nonce(l.noID)+1,
		ledger.DadosRegistrarIdentidade{CarteiraID: l.noID, ChavePublica: l.chaves.Publica, EmpresaID: l.empresa, Perfil: "no"}, l.chaves)
	if err == nil {
		_, err = l.submeterSemTrava(cmd)
	}
	if err != nil {
		registrarTecnico("LEDGER_REGISTRO_NO_PENDENTE empresa=%s erro=%q", l.empresa, err.Error())
	}
}

func (l *LedgerDistribuido) NovoComandoNo(tipo ledger.TipoOperacao, dados any) (ledger.Comando, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return ledger.NovoComandoAssinado(tipo, l.noID, l.store.Nonce(l.noID)+1, dados, l.chaves)
}

// SubmeterDoNo reserva o nonce e confirma o comando sob a mesma trava. Isso
// evita que duas recargas simultâneas sejam assinadas com o mesmo nonce.
func (l *LedgerDistribuido) SubmeterDoNo(tipo ledger.TipoOperacao, dados any) (ledger.Registro, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	comando, err := ledger.NovoComandoAssinado(tipo, l.noID, l.store.Nonce(l.noID)+1, dados, l.chaves)
	if err != nil {
		return ledger.Registro{}, err
	}
	return l.submeterSemTrava(comando)
}

func (l *LedgerDistribuido) Submeter(comando ledger.Comando) (ledger.Registro, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.submeterSemTrava(comando)
}

func (l *LedgerDistribuido) prepararVoto(comando ledger.Comando) (respostaLedger, error) {
	if err := l.store.Preparar(comando, duracaoPreparacaoLedger); err != nil {
		return respostaLedger{}, err
	}
	registro, err := l.store.Proposta(comando.ID)
	if err != nil {
		return respostaLedger{}, err
	}
	voto, err := ledger.AssinarVoto(registro.Hash, l.chaves)
	return respostaLedger{EmpresaID: l.empresa, Status: "preparada", Registro: registro, Voto: voto}, err
}

func (l *LedgerDistribuido) submeterSemTrava(comando ledger.Comando) (ledger.Registro, error) {
	local, err := l.prepararVoto(comando)
	if err != nil {
		return ledger.Registro{}, err
	}
	registro := local.Registro
	if len(registro.Votos) != 0 {
		return registro, nil
	}
	registro.Votos = map[string]string{l.empresa: local.Voto}
	type preparacao struct {
		par      EmpresaRemota
		resposta respostaLedger
		err      error
	}
	respostas := make(chan preparacao, len(l.pares))
	tentadas := map[string]bool{l.empresa: true}
	for _, par := range l.pares {
		tentadas[par.ID] = true
		go func(par EmpresaRemota) {
			var resposta respostaLedger
			err := l.chamar(par, "/api/v1/ledger/prepare", comando, comando.ID, &resposta)
			respostas <- preparacao{par, resposta, err}
		}(par)
	}
	for range l.pares {
		r := <-respostas
		if r.err == nil && r.resposta.EmpresaID == r.par.ID && r.resposta.Registro.Hash == registro.Hash &&
			ledger.VerificarVoto(registro.Hash, r.resposta.Voto, l.chaveDaEmpresa(r.par.ID)) {
			registro.Votos[r.par.ID] = r.resposta.Voto
		}
	}
	if err := l.receberCertificado(registro); err != nil {
		l.abortarPreparadas(comando.ID, tentadas)
		return ledger.Registro{}, err
	}

	// A decisão certificada já está no disco local. A entrega aos pares pode
	// ser repetida pela sincronização quando a resposta ou a conexão se perde.
	var entregas sync.WaitGroup
	for _, par := range l.pares {
		entregas.Add(1)
		go func(par EmpresaRemota) {
			defer entregas.Done()
			var resposta respostaLedger
			if err := l.chamar(par, "/api/v1/ledger/commit", registro, comando.ID, &resposta); err != nil {
				registrarTecnico("LEDGER_COMMIT_PENDENTE par=%s comando=%s erro=%q", par.ID, comando.ID, err.Error())
			}
		}(par)
	}
	entregas.Wait()
	registrar("LEDGER_CONFIRMADO comando=%s tipo=%s votos=%d", comando.ID, comando.Tipo, len(registro.Votos))
	return registro, nil
}

func (l *LedgerDistribuido) receberCertificado(registro ledger.Registro) error {
	quorum := (len(l.pares)+1)/2 + 1
	if len(registro.Votos) < quorum || !registro.ConfirmadoEm.Equal(registro.Comando.CriadoEm) {
		return errors.New("registro não possui certificado de quórum")
	}
	chaves := make(map[string]bool)
	for empresa, assinatura := range registro.Votos {
		chave := l.chaveDaEmpresa(empresa)
		if ledger.VerificarVoto(registro.Hash, assinatura, chave) {
			chaves[chave] = true
		}
	}
	if len(chaves) < quorum {
		return errors.New("registro não possui votos válidos da maioria")
	}
	return l.store.Importar(registro)
}

func (l *LedgerDistribuido) chaveDaEmpresa(empresa string) string {
	if empresa == l.empresa {
		return l.chaves.Publica
	}
	par, ok := l.parPorID(empresa)
	if !ok {
		return ""
	}
	if chave, encontrada := l.chavesPares.Load(empresa); encontrada {
		return chave.(string)
	}
	if identidade, encontrada := l.store.Identidade("node:" + empresa); encontrada {
		chave, _ := l.chavesPares.LoadOrStore(empresa, identidade.ChavePublica)
		return chave.(string)
	}
	resp, err := l.cliente.Get(par.URLBase + "/api/v1/ledger/key")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var identidade chaveLedger
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&identidade) != nil || identidade.EmpresaID != empresa || identidade.Publica == "" {
		return ""
	}
	chave, _ := l.chavesPares.LoadOrStore(empresa, identidade.Publica)
	return chave.(string)
}

func (l *LedgerDistribuido) abortarPreparadas(id string, empresas map[string]bool) {
	for empresa := range empresas {
		if empresa == l.empresa {
			_ = l.store.Abortar(id)
			continue
		}
		if par, ok := l.parPorID(empresa); ok {
			go func() {
				var r respostaLedger
				_ = l.chamar(par, "/api/v1/ledger/abort", identificarComandoLedger{ID: id}, id, &r)
			}()
		}
	}
}

func (l *LedgerDistribuido) parPorID(id string) (EmpresaRemota, bool) {
	for _, p := range l.pares {
		if p.ID == id {
			return p, true
		}
	}
	return EmpresaRemota{}, false
}

func (l *LedgerDistribuido) chamar(par EmpresaRemota, caminho string, corpo any, idempotencia string, destino any) error {
	brutos, err := json.Marshal(corpo)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), l.cliente.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, par.URLBase+caminho, bytes.NewReader(brutos))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencia)
	resp, err := l.cliente.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		limitado, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%s respondeu %d: %s", par.ID, resp.StatusCode, string(limitado))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, limiteRespostaREST)).Decode(destino)
}

func (l *LedgerDistribuido) sincronizar() {
	for _, par := range l.pares {
		ctx, cancel := context.WithTimeout(context.Background(), l.cliente.Timeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, par.URLBase+"/api/v1/ledger/records", nil)
		if err != nil {
			cancel()
			continue
		}
		resp, err := l.cliente.Do(req)
		if err != nil {
			cancel()
			continue
		}
		var registros []ledger.Registro
		if resp.StatusCode == http.StatusOK {
			_ = json.NewDecoder(io.LimitReader(resp.Body, 8*limiteRespostaREST)).Decode(&registros)
		}
		resp.Body.Close()
		cancel()
		for _, r := range registros {
			if len(r.Votos) == 0 {
				continue
			}
			if err := l.receberCertificado(r); err != nil && !stringsContem(err.Error(), "encadeamento inválido") {
				registrarTecnico("LEDGER_SINCRONIA_FALHOU par=%s registro=%s erro=%q", par.ID, r.Comando.ID, err.Error())
			}
		}
	}
}

func stringsContem(texto, trecho string) bool {
	return len(texto) >= len(trecho) && bytes.Contains([]byte(texto), []byte(trecho))
}

func (l *LedgerDistribuido) Store() *ledger.Store         { return l.store }
func (l *LedgerDistribuido) NoID() string                 { return l.noID }
func (l *LedgerDistribuido) ChavesNo() ledger.ParDeChaves { return l.chaves }

func (l *LedgerDistribuido) Resumo() resumoLedger {
	registros := l.store.Registros()
	resultado := resumoLedger{EmpresaID: l.empresa, Registros: len(registros), Auditoria: "válida", Saldos: map[string]ledger.Saldo{}, Escrows: map[string]ledger.Escrow{}, Viagens: l.store.Viagens()}
	if err := l.store.Auditar(); err != nil {
		resultado.Auditoria = err.Error()
	}
	carteiras := map[string]bool{}
	escrows := map[string]bool{}
	for _, r := range registros {
		recursos, _ := recursosPublicos(r.Comando)
		for _, c := range recursos.carteiras {
			carteiras[c] = true
		}
		for _, e := range recursos.escrows {
			escrows[e] = true
		}
	}
	for c := range carteiras {
		resultado.Saldos[c] = l.store.Saldo(c)
	}
	for e := range escrows {
		if v, ok := l.store.Escrow(e); ok {
			resultado.Escrows[e] = v
		}
	}
	return resultado
}

type recursosResumo struct{ carteiras, escrows []string }

func recursosPublicos(c ledger.Comando) (recursosResumo, error) {
	var r recursosResumo
	switch c.Tipo {
	case ledger.OperacaoRegistrarIdentidade:
		d, e := ledger.DecodificarDados[ledger.DadosRegistrarIdentidade](c)
		r.carteiras = []string{d.CarteiraID}
		return r, e
	case ledger.OperacaoEmitirCreditos:
		d, e := ledger.DecodificarDados[ledger.DadosEmitirCreditos](c)
		r.carteiras = []string{d.CarteiraID}
		return r, e
	case ledger.OperacaoBloquearEscrow:
		d, e := ledger.DecodificarDados[ledger.DadosBloquearEscrow](c)
		r.carteiras = append(r.carteiras, d.PassageiroID)
		for _, b := range d.Beneficiarios {
			r.carteiras = append(r.carteiras, b.CarteiraID)
		}
		r.escrows = []string{d.EscrowID}
		return r, e
	case ledger.OperacaoLiquidarEscrow:
		d, e := ledger.DecodificarDados[ledger.DadosLiquidarEscrow](c)
		r.escrows = []string{d.EscrowID}
		return r, e
	case ledger.OperacaoCancelarEscrow:
		d, e := ledger.DecodificarDados[ledger.DadosCancelarEscrow](c)
		for _, retencao := range d.Retencoes {
			r.carteiras = append(r.carteiras, retencao.CarteiraID)
		}
		r.escrows = []string{d.EscrowID}
		return r, e
	}
	return r, nil
}

func ordenarRegistros(registros []ledger.Registro) {
	sort.SliceStable(registros, func(i, j int) bool { return registros[i].ConfirmadoEm.Before(registros[j].ConfirmadoEm) })
}
