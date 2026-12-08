package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cenarioTeste struct {
	t      *testing.T
	store  *Store
	no     ParDeChaves
	pass   ParDeChaves
	mot    ParDeChaves
	nonces map[string]uint64
}

func novoCenario(t *testing.T) *cenarioTeste {
	t.Helper()
	no, _ := GerarParDeChaves()
	pass, _ := GerarParDeChaves()
	mot, _ := GerarParDeChaves()
	s, err := Abrir(filepath.Join(t.TempDir(), "ledger.json"), map[string]string{"node:empresa-a": no.Publica})
	if err != nil {
		t.Fatal(err)
	}
	c := &cenarioTeste{t: t, store: s, no: no, pass: pass, mot: mot, nonces: map[string]uint64{}}
	c.confirmar(OperacaoRegistrarIdentidade, "empresa-a:passageiro", pass, DadosRegistrarIdentidade{CarteiraID: "empresa-a:passageiro", ChavePublica: pass.Publica, EmpresaID: "empresa-a", Perfil: "passageiro"})
	c.confirmar(OperacaoRegistrarIdentidade, "empresa-b:motorista", mot, DadosRegistrarIdentidade{CarteiraID: "empresa-b:motorista", ChavePublica: mot.Publica, EmpresaID: "empresa-b", Perfil: "motorista"})
	c.confirmar(OperacaoEmitirCreditos, "node:empresa-a", no, DadosEmitirCreditos{CarteiraID: "empresa-a:passageiro", Valor: 10000, Motivo: "recarga de teste", Referencia: "rec-cenario"})
	return c
}

func (c *cenarioTeste) comando(tipo TipoOperacao, autor string, chaves ParDeChaves, dados any) Comando {
	c.t.Helper()
	c.nonces[autor]++
	cmd, err := NovoComandoAssinado(tipo, autor, c.nonces[autor], dados, chaves)
	if err != nil {
		c.t.Fatal(err)
	}
	return cmd
}

func (c *cenarioTeste) confirmar(tipo TipoOperacao, autor string, chaves ParDeChaves, dados any) Registro {
	c.t.Helper()
	cmd := c.comando(tipo, autor, chaves, dados)
	if err := c.store.Preparar(cmd, time.Second); err != nil {
		c.t.Fatal(err)
	}
	r, err := c.store.Confirmar(cmd.ID)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func TestEscrowLiquidaTodosOsTrechosAtomicamente(t *testing.T) {
	c := novoCenario(t)
	c.confirmar(OperacaoBloquearEscrow, "empresa-a:passageiro", c.pass, DadosBloquearEscrow{EscrowID: "esc-1", ItinerarioID: "iti-1", PassageiroID: "empresa-a:passageiro", Beneficiarios: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 3500, EmpresaID: "empresa-b", TrechoID: "CAR-1/0"}}})
	if got := c.store.Saldo("empresa-a:passageiro"); got.Disponivel != 6500 || got.Bloqueado != 3500 {
		t.Fatalf("saldo bloqueado incorreto: %+v", got)
	}
	c.confirmar(OperacaoLiquidarEscrow, "node:empresa-a", c.no, DadosLiquidarEscrow{EscrowID: "esc-1"})
	if got := c.store.Saldo("empresa-b:motorista"); got.Disponivel != 3500 {
		t.Fatalf("motorista não recebeu: %+v", got)
	}
	if got := c.store.Saldo("empresa-a:passageiro"); got.Bloqueado != 0 {
		t.Fatalf("bloqueio não liberado: %+v", got)
	}
	if err := c.store.Auditar(); err != nil {
		t.Fatal(err)
	}
}

func TestEscrowCancelaComDevolucaoERetencaoDeterministicas(t *testing.T) {
	c := novoCenario(t)
	c.confirmar(OperacaoBloquearEscrow, "empresa-a:passageiro", c.pass, DadosBloquearEscrow{EscrowID: "esc-2", ItinerarioID: "iti-2", PassageiroID: "empresa-a:passageiro", Beneficiarios: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 4000}}})
	c.confirmar(OperacaoCancelarEscrow, "empresa-a:passageiro", c.pass, DadosCancelarEscrow{EscrowID: "esc-2", Devolucao: 3200, Retencoes: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 800}}, Motivo: "cancelamento tardio com retenção de 20%"})
	if got := c.store.Saldo("empresa-a:passageiro"); got.Disponivel != 9200 || got.Bloqueado != 0 {
		t.Fatalf("devolução incorreta: %+v", got)
	}
	if got := c.store.Saldo("empresa-b:motorista"); got.Disponivel != 800 {
		t.Fatalf("retenção incorreta: %+v", got)
	}
}

func TestAssinaturaNonceEGastoDuploSaoRejeitados(t *testing.T) {
	c := novoCenario(t)
	dados := DadosBloquearEscrow{EscrowID: "esc-a", ItinerarioID: "iti-a", PassageiroID: "empresa-a:passageiro", Beneficiarios: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 8000}}}
	primeiro := c.comando(OperacaoBloquearEscrow, "empresa-a:passageiro", c.pass, dados)
	if err := c.store.Preparar(primeiro, time.Second); err != nil {
		t.Fatal(err)
	}
	dadosSegundo := DadosBloquearEscrow{EscrowID: "esc-b", ItinerarioID: "iti-b", PassageiroID: dados.PassageiroID, Beneficiarios: dados.Beneficiarios}
	segundo, err := NovoComandoAssinado(OperacaoBloquearEscrow, primeiro.Autor, primeiro.Nonce, dadosSegundo, c.pass)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.store.Preparar(segundo, time.Second); err == nil || !strings.Contains(err.Error(), "já está preparado") {
		t.Fatalf("esperava conflito de preparação, obtive %v", err)
	}
	forjada := primeiro
	forjada.Assinatura = segundo.Assinatura
	if err := forjada.VerificarAssinatura(); err == nil {
		t.Fatal("assinatura forjada foi aceita")
	}
	if _, err := c.store.Confirmar(primeiro.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.store.Preparar(segundo, time.Second); err == nil || !strings.Contains(err.Error(), "nonce inválido") {
		t.Fatalf("esperava recusa de nonce repetido, obtive %v", err)
	}
	novoNonce := c.comando(OperacaoBloquearEscrow, primeiro.Autor, c.pass, dadosSegundo)
	if err := c.store.Preparar(novoNonce, time.Second); err == nil || !strings.Contains(err.Error(), "saldo insuficiente") {
		t.Fatalf("esperava recusa de saldo insuficiente com nonce válido, obtive %v", err)
	}
	if saldo := c.store.Saldo(dados.PassageiroID); saldo != (Saldo{Disponivel: 2000, Bloqueado: 8000}) {
		t.Fatalf("as recusas alteraram o saldo: %+v", saldo)
	}
}

func TestReputacaoExigeParticipacaoNoItinerario(t *testing.T) {
	c := novoCenario(t)
	c.confirmar(OperacaoBloquearEscrow, "empresa-a:passageiro", c.pass, DadosBloquearEscrow{EscrowID: "esc-r", ItinerarioID: "iti-r", PassageiroID: "empresa-a:passageiro", Beneficiarios: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 1000}}})
	c.confirmar(OperacaoRegistrarReputacao, "empresa-a:passageiro", c.pass, DadosReputacao{EventoID: "rep-1", ItinerarioID: "iti-r", AlvoID: "empresa-b:motorista", Tipo: "avaliacao", Nota: 5, Descricao: "viagem concluída"})
	if got := c.store.Reputacao("empresa-b:motorista"); len(got) != 1 || got[0].Nota != 5 {
		t.Fatalf("evento não registrado: %+v", got)
	}
}

func TestRepasseAguardaConclusaoDasTresCaronas(t *testing.T) {
	c := novoCenario(t)
	motoristaA, _ := GerarParDeChaves()
	motoristaC, _ := GerarParDeChaves()
	c.confirmar(OperacaoRegistrarIdentidade, "motorista-a", motoristaA, DadosRegistrarIdentidade{CarteiraID: "motorista-a", ChavePublica: motoristaA.Publica, EmpresaID: "empresa-a", Perfil: "motorista"})
	c.confirmar(OperacaoRegistrarIdentidade, "motorista-c", motoristaC, DadosRegistrarIdentidade{CarteiraID: "motorista-c", ChavePublica: motoristaC.Publica, EmpresaID: "empresa-c", Perfil: "motorista"})
	saida := time.Now().Add(48 * time.Hour)
	const passageiro = "empresa-a:passageiro"
	c.confirmar(OperacaoEmitirCreditos, "node:empresa-a", c.no, DadosEmitirCreditos{CarteiraID: passageiro, Valor: 5000, Referencia: "rec-tres-caronas"})
	c.confirmar(OperacaoBloquearEscrow, passageiro, c.pass, DadosBloquearEscrow{
		EscrowID: "esc-tres", ItinerarioID: "iti-tres", PassageiroID: passageiro, EmpresaPagadora: "empresa-a", PrimeiraSaida: &saida,
		Beneficiarios: []Beneficiario{
			{CarteiraID: "motorista-a", EmpresaID: "empresa-a", TrechoID: "CAR-1/0", Valor: 2500},
			{CarteiraID: "empresa-b:motorista", EmpresaID: "empresa-b", TrechoID: "CAR-2/0", Valor: 3500},
			{CarteiraID: "motorista-c", EmpresaID: "empresa-c", TrechoID: "CAR-3/0", Valor: 4500},
		},
	})
	concluir := func(empresa, motorista, carona string, chaves ParDeChaves) Registro {
		c.confirmar(OperacaoRegistrarViagem, motorista, chaves, DadosRegistrarViagem{
			ViagemID: "trip-" + carona, EmpresaID: empresa, CaronaID: carona,
			Participacoes: []ParticipacaoViagem{{EscrowID: "esc-tres", ItinerarioID: "iti-tres", PassageiroID: passageiro}},
		})
		return c.confirmar(OperacaoConcluirCarona, motorista, chaves, DadosConcluirCarona{EmpresaID: empresa, CaronaID: carona})
	}
	concluir("empresa-a", "motorista-a", "CAR-1", motoristaA)
	concluir("empresa-b", "empresa-b:motorista", "CAR-2", c.mot)
	if c.store.Saldo("motorista-a").Disponivel != 0 || c.store.Saldo("empresa-b:motorista").Disponivel != 0 ||
		c.store.Saldo("motorista-c").Disponivel != 0 || c.store.Saldo(passageiro).Bloqueado != 10500 {
		t.Fatal("houve liberação de créditos antes da conclusão do itinerário")
	}
	fim := concluir("empresa-c", "motorista-c", "CAR-3", motoristaC)
	for carteira, valor := range map[string]int64{"motorista-a": 2500, "empresa-b:motorista": 3500, "motorista-c": 4500} {
		if saldo := c.store.Saldo(carteira); saldo != (Saldo{Disponivel: valor}) {
			t.Fatalf("repasse para %s: %+v, esperado %d", carteira, saldo, valor)
		}
	}
	if saldo := c.store.Saldo(passageiro); saldo != (Saldo{Disponivel: 4500}) {
		t.Fatalf("saldo final do passageiro: %+v", saldo)
	}
	repasses := c.store.Repasses(fim.Comando.CriadoEm.UTC().Format("2006-01"))
	if len(repasses) != 3 || repasses[0].EmpresaPagadora != "empresa-a" || repasses[2].EmpresaMotorista != "empresa-c" {
		t.Fatalf("acerto inconsistente: %+v", repasses)
	}
	if err := c.store.Auditar(); err != nil {
		t.Fatal(err)
	}
}

func TestRedeCalculaCancelamentoERegistraOcorrencias(t *testing.T) {
	c := novoCenario(t)
	const passageiro = "empresa-a:passageiro"
	const motorista = "empresa-b:motorista"
	saida := time.Now().Add(time.Hour)
	for _, id := range []string{"tardio", "ausente"} {
		c.confirmar(OperacaoBloquearEscrow, passageiro, c.pass, DadosBloquearEscrow{EscrowID: id, ItinerarioID: "iti-" + id, PassageiroID: passageiro, EmpresaPagadora: "empresa-a", PrimeiraSaida: &saida,
			Beneficiarios: []Beneficiario{{CarteiraID: motorista, EmpresaID: "empresa-b", TrechoID: "CAR-1/0", Valor: 2000}},
		})
	}
	c.confirmar(OperacaoCancelarEscrow, "node:empresa-a", c.no, DadosCancelarEscrow{EscrowID: "tardio", Modalidade: "passageiro"})
	c.confirmar(OperacaoRegistrarViagem, motorista, c.mot, DadosRegistrarViagem{ViagemID: "trip-ausente", EmpresaID: "empresa-b", CaronaID: "CAR-1", Ausentes: []string{"ausente"}, ConferirEmbarques: true})
	c.confirmar(OperacaoRegistrarReputacao, passageiro, c.pass, DadosReputacao{EventoID: "denuncia-1", ItinerarioID: "iti-ausente", AlvoID: motorista, Tipo: "denuncia", Descricao: "ocorrência relatada pelo passageiro"})
	if saldo := c.store.Saldo(passageiro); saldo.Disponivel != 9600 || saldo.Bloqueado != 0 {
		t.Fatalf("saldo após as duas devoluções: %+v", saldo)
	}
	if eventos := c.store.Reputacao(passageiro); len(eventos) != 2 || eventos[0].Tipo != "cancelamento_tardio" || eventos[1].Tipo != "ausencia_embarque" {
		t.Fatalf("ocorrências do passageiro: %+v", eventos)
	}
	if eventos := c.store.Reputacao(motorista); len(eventos) != 1 || eventos[0].Tipo != "denuncia" {
		t.Fatalf("denúncia do motorista: %+v", eventos)
	}
	if err := c.store.Auditar(); err != nil {
		t.Fatal(err)
	}
}

func TestMotoristaRegistraEmbarqueAntesDoPagamento(t *testing.T) {
	c := novoCenario(t)
	c.confirmar(OperacaoBloquearEscrow, "empresa-a:passageiro", c.pass, DadosBloquearEscrow{EscrowID: "esc-trip", ItinerarioID: "iti-trip", PassageiroID: "empresa-a:passageiro", Beneficiarios: []Beneficiario{{CarteiraID: "empresa-b:motorista", Valor: 2500, EmpresaID: "empresa-b", TrechoID: "CAR-009/0"}}})
	participacao := ParticipacaoViagem{ItinerarioID: "iti-trip", PassageiroID: "empresa-a:passageiro", EscrowID: "esc-trip"}
	forjada := c.comando(OperacaoRegistrarViagem, "empresa-a:passageiro", c.pass, DadosRegistrarViagem{ViagemID: "trip-forjada", EmpresaID: "empresa-b", CaronaID: "CAR-009", Participacoes: []ParticipacaoViagem{participacao}})
	if err := c.store.Preparar(forjada, time.Second); err == nil {
		t.Fatal("passageiro não deveria iniciar a corrida no lugar do motorista")
	}
	c.confirmar(OperacaoRegistrarViagem, "empresa-b:motorista", c.mot, DadosRegistrarViagem{ViagemID: "trip-1", EmpresaID: "empresa-b", CaronaID: "CAR-009", Participacoes: []ParticipacaoViagem{participacao}})
	if c.store.ProntoParaLiquidar("esc-trip") {
		t.Fatal("embarque ainda não autoriza liquidação")
	}
	cancelamento := c.comando(OperacaoCancelarEscrow, "empresa-a:passageiro", c.pass, DadosCancelarEscrow{EscrowID: "esc-trip", Devolucao: 2500})
	if err := c.store.Preparar(cancelamento, time.Second); err == nil {
		t.Fatal("embarque confirmado não deveria poder ser cancelado")
	}
}

// TestLedgerAdulteradoNaoAbre simula a adulteração do arquivo do ledger e verifica se a abertura subsequente falha devido à assinatura inválida.
func TestLedgerAdulteradoNaoAbre(t *testing.T) {
	c := novoCenario(t)
	caminho := c.store.caminho
	brutos, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatal(err)
	}
	var snap snapshot
	if err := json.Unmarshal(brutos, &snap); err != nil {
		t.Fatal(err)
	}
	snap.Registros[len(snap.Registros)-1].Hash = "0000"
	brutos, _ = json.Marshal(snap)
	if err := os.WriteFile(caminho, brutos, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Abrir(caminho, map[string]string{"node:empresa-a": c.no.Publica}); err == nil {
		t.Fatal("ledger adulterado deveria ser rejeitado")
	}
}
