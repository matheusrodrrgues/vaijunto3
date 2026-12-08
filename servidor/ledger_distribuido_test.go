package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"vaijunto/auditoria"
	"vaijunto/ledger"
)

func TestLedgerDistribuidoMantemQuorumComUmNoForaERecuperaReplica(t *testing.T) {
	nomes := []string{"empresa-a", "empresa-b", "empresa-c"}
	var mu sync.RWMutex
	handlers := map[string]http.Handler{}
	bloqueados := map[string]bool{}
	semCommit := map[string]bool{}
	historicoAdulterado := map[string][]ledger.Registro{}
	urls := map[string]string{}
	for _, nome := range nomes {
		nome := nome
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.RLock()
			bloqueado := bloqueados[nome]
			commitIndisponivel := semCommit[nome]
			h := handlers[nome]
			registros := historicoAdulterado[nome]
			mu.RUnlock()
			if bloqueado {
				http.Error(w, "nó fora", http.StatusServiceUnavailable)
				return
			}
			if commitIndisponivel && r.URL.Path == "/api/v1/ledger/commit" {
				http.Error(w, "commit indisponível", http.StatusServiceUnavailable)
				return
			}
			if registros != nil && r.URL.Path == "/api/v1/ledger/records" {
				_ = json.NewEncoder(w).Encode(registros)
				return
			}
			h.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		urls[nome] = srv.URL
	}
	ledgers := map[string]*LedgerDistribuido{}
	for _, nome := range nomes {
		pares := []EmpresaRemota{}
		for _, outro := range nomes {
			if outro != nome {
				pares = append(pares, EmpresaRemota{ID: outro, URLBase: urls[outro]})
			}
		}
		cfg := ConfiguracaoServidor{EmpresaID: nome, EmpresaNome: nome, TimeoutREST: 500 * time.Millisecond, Pares: pares, ArquivoLedger: filepath.Join(t.TempDir(), nome, "ledger.json"), ArquivoChaveNo: filepath.Join(t.TempDir(), nome, "node-key.json")}
		ld, err := NovoLedgerDistribuido(cfg)
		if err != nil {
			t.Fatal(err)
		}
		estado := NovoEstadoEmpresa(nome, nome)
		estado.ledger = ld
		ledgers[nome] = ld
		mu.Lock()
		handlers[nome] = NovaAPIREST(cfg, estado)
		mu.Unlock()
	}
	for _, nome := range nomes {
		ledgers[nome].garantirIdentidadeNo()
	}
	chaves, err := auditoria.ColetarChaves(context.Background(), urls)
	if err != nil {
		t.Fatal(err)
	}
	pass, _ := ledger.GerarParDeChaves()
	passID := ledger.CarteiraIDDaChave(pass.Publica)
	cmdID, _ := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarIdentidade, passID, 1, ledger.DadosRegistrarIdentidade{CarteiraID: passID, ChavePublica: pass.Publica, Perfil: "passageiro"}, pass)
	if _, err := ledgers["empresa-a"].Submeter(cmdID); err != nil {
		t.Fatal(err)
	}
	mot, _ := ledger.GerarParDeChaves()
	motID := ledger.CarteiraIDDaChave(mot.Publica)
	cmdMot, _ := ledger.NovoComandoAssinado(ledger.OperacaoRegistrarIdentidade, motID, 1, ledger.DadosRegistrarIdentidade{CarteiraID: motID, ChavePublica: mot.Publica, Perfil: "motorista"}, mot)
	if _, err := ledgers["empresa-b"].Submeter(cmdMot); err != nil {
		t.Fatal(err)
	}
	emissao, err := ledgers["empresa-a"].NovoComandoNo(ledger.OperacaoEmitirCreditos, ledger.DadosEmitirCreditos{CarteiraID: passID, Valor: 10000, Motivo: "teste", Referencia: "rec-quorum"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ledgers["empresa-a"].Submeter(emissao); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	bloqueados["empresa-c"] = true
	mu.Unlock()
	escrow, _ := ledger.NovoComandoAssinado(ledger.OperacaoBloquearEscrow, passID, 2, ledger.DadosBloquearEscrow{EscrowID: "esc-quorum", ItinerarioID: "iti-quorum", PassageiroID: passID, Beneficiarios: []ledger.Beneficiario{{CarteiraID: motID, Valor: 3000}}}, pass)
	if _, err := ledgers["empresa-a"].Submeter(escrow); err != nil {
		t.Fatalf("rede deveria operar com 2 de 3 nós: %v", err)
	}
	for _, nome := range []string{"empresa-a", "empresa-b"} {
		saldo := ledgers[nome].store.Saldo(passID)
		if saldo.Disponivel != 7000 || saldo.Bloqueado != 3000 {
			t.Fatalf("réplica %s divergente: %+v", nome, saldo)
		}
	}
	if _, ok := ledgers["empresa-c"].store.Escrow("esc-quorum"); ok {
		t.Fatal("nó interrompido não deveria ter recebido o registro")
	}
	mu.Lock()
	bloqueados["empresa-c"] = false
	bloqueados["empresa-b"] = true
	adulterado := ledgers["empresa-a"].store.Registros()
	ultimo := len(adulterado) - 1
	original := adulterado[ultimo]
	adulterado[ultimo].Votos = map[string]string{"empresa-a": original.Votos["empresa-a"]}
	historicoAdulterado["empresa-a"] = adulterado
	mu.Unlock()
	if _, _, err := auditoria.Verificar(context.Background(), map[string]string{"empresa-a": urls["empresa-a"]}, chaves); err == nil {
		t.Fatal("auditor independente aceitou histórico com só um voto")
	}
	ledgers["empresa-c"].sincronizar()
	if _, ok := ledgers["empresa-c"].store.Escrow("esc-quorum"); ok {
		t.Fatal("réplica importou um registro com apenas um voto")
	}
	mu.Lock()
	adulterado[ultimo] = original
	adulterado[len(adulterado)-1].Hash = "historico-adulterado"
	historicoAdulterado["empresa-a"] = adulterado
	mu.Unlock()
	if _, _, err := auditoria.Verificar(context.Background(), map[string]string{"empresa-a": urls["empresa-a"]}, chaves); err == nil {
		t.Fatal("auditor independente aceitou hash adulterado")
	}
	ledgers["empresa-c"].sincronizar()
	if _, ok := ledgers["empresa-c"].store.Escrow("esc-quorum"); ok {
		t.Fatal("réplica importou um registro adulterado")
	}
	mu.Lock()
	adulterado[ultimo] = original
	adulterado[ultimo].Comando.Dados = json.RawMessage(`{"escrow_id":"esc-quorum","itinerario_id":"itinerario-alterado"}`)
	mu.Unlock()
	if _, _, err := auditoria.Verificar(context.Background(), map[string]string{"empresa-a": urls["empresa-a"]}, chaves); err == nil {
		t.Fatal("auditor independente aceitou um comando alterado que conservava hash e votos originais")
	}
	mu.Lock()
	delete(historicoAdulterado, "empresa-a")
	bloqueados["empresa-b"] = false
	mu.Unlock()
	if _, _, err := auditoria.Verificar(context.Background(), urls, chaves); err == nil {
		t.Fatal("auditoria aceitou uma réplica atrasada como sincronizada")
	}
	ledgers["empresa-c"].sincronizar()
	if esc, ok := ledgers["empresa-c"].store.Escrow("esc-quorum"); !ok || esc.Status != ledger.EscrowBloqueado {
		t.Fatalf("réplica não se recuperou: %+v %t", esc, ok)
	}
	replicas, _, err := auditoria.Verificar(context.Background(), urls, chaves)
	if err != nil || len(replicas) != 3 {
		t.Fatalf("auditoria das três réplicas após recuperação: %v %+v", err, replicas)
	}
	mu.Lock()
	bloqueados["empresa-a"], bloqueados["empresa-b"] = true, true
	mu.Unlock()
	_, estadoAuditado, err := auditoria.Verificar(context.Background(), map[string]string{"empresa-c": urls["empresa-c"]}, chaves)
	if err != nil {
		t.Fatalf("auditoria deveria funcionar sem A e B: %v", err)
	}
	historico, err := auditoria.Consultar(estadoAuditado, passID, "")
	if err != nil || historico.Saldo == nil || *historico.Saldo != (ledger.Saldo{Disponivel: 7000, Bloqueado: 3000}) {
		t.Fatalf("saldo auditado por C: %v %+v", err, historico)
	}
	mu.Lock()
	bloqueados["empresa-a"], bloqueados["empresa-b"] = false, false
	semCommit["empresa-b"], semCommit["empresa-c"] = true, true
	mu.Unlock()
	certificado, err := ledgers["empresa-a"].SubmeterDoNo(ledger.OperacaoEmitirCreditos, ledger.DadosEmitirCreditos{CarteiraID: passID, Valor: 1000, Motivo: "teste", Referencia: "rec-entrega-atrasada"})
	if err != nil || len(certificado.Votos) < 2 {
		t.Fatalf("decisão com maioria deveria sobreviver à falha de entrega: %v", err)
	}
	if saldo := ledgers["empresa-b"].store.Saldo(passID); saldo.Disponivel != 7000 {
		t.Fatalf("nó não deveria aplicar efeitos antes de receber o certificado: %+v", saldo)
	}
	ledgers["empresa-b"].sincronizar()
	if saldo := ledgers["empresa-b"].store.Saldo(passID); saldo.Disponivel != 8000 {
		t.Fatalf("sincronização não aplicou o certificado: %+v", saldo)
	}
	mu.Lock()
	bloqueados["empresa-b"], bloqueados["empresa-c"] = true, true
	mu.Unlock()
	if _, err := ledgers["empresa-a"].SubmeterDoNo(ledger.OperacaoEmitirCreditos, ledger.DadosEmitirCreditos{CarteiraID: passID, Valor: 1000, Motivo: "teste", Referencia: "rec-sem-quorum"}); err == nil {
		t.Fatal("operação sem quórum deveria ser recusada")
	}
	if saldo := ledgers["empresa-a"].store.Saldo(passID); saldo.Disponivel != 8000 {
		t.Fatalf("operação sem quórum alterou o saldo: %+v", saldo)
	}
}
