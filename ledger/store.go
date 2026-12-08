package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type pendencia struct {
	Comando  Comando   `json:"comando"`
	Recursos []string  `json:"recursos"`
	ExpiraEm time.Time `json:"expira_em"`
}

type snapshot struct {
	Registros []Registro  `json:"registros"`
	Pendentes []pendencia `json:"pendentes,omitempty"`
}

type Store struct {
	mu          sync.RWMutex
	caminho     string
	identidades map[string]Identidade
	saldos      map[string]Saldo
	emissoes    map[string]DadosEmitirCreditos
	escrows     map[string]Escrow
	viagens     map[string]EventoViagem
	reputacao   []EventoReputacao
	repasses    []Repasse
	registros   map[string]Registro
	ordem       []string
	nonces      map[string]uint64
	cabecas     map[string]string
	pendentes   map[string]pendencia
	bloqueios   map[string]string
	emissores   map[string]string
}

func Abrir(caminho string, emissores map[string]string) (*Store, error) {
	s := novoStore(caminho, emissores)
	brutos, err := os.ReadFile(caminho)
	if caminho != "" && os.IsNotExist(err) {
		brutos, err = os.ReadFile(caminho + ".bak")
	}
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var snap snapshot
	if err := json.Unmarshal(brutos, &snap); err != nil {
		return nil, fmt.Errorf("ledger corrompido: %w", err)
	}
	for _, r := range snap.Registros {
		if err := s.aplicarRegistroSemLock(r, true); err != nil {
			return nil, fmt.Errorf("ledger adulterado no registro %s: %w", r.Comando.ID, err)
		}
	}
	agora := time.Now()
	for _, p := range snap.Pendentes {
		if agora.Before(p.ExpiraEm) {
			s.pendentes[p.Comando.ID] = p
			for _, recurso := range p.Recursos {
				s.bloqueios[recurso] = p.Comando.ID
			}
		}
	}
	return s, nil
}

func novoStore(caminho string, emissores map[string]string) *Store {
	copiaEmissores := make(map[string]string, len(emissores))
	for k, v := range emissores {
		copiaEmissores[k] = v
	}
	return &Store{caminho: caminho, identidades: map[string]Identidade{}, saldos: map[string]Saldo{}, emissoes: map[string]DadosEmitirCreditos{}, escrows: map[string]Escrow{}, viagens: map[string]EventoViagem{}, registros: map[string]Registro{}, nonces: map[string]uint64{}, cabecas: map[string]string{}, pendentes: map[string]pendencia{}, bloqueios: map[string]string{}, emissores: copiaEmissores}
}

func (s *Store) Preparar(c Comando, duracao time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existente, ok := s.registros[c.ID]; ok {
		if string(existente.Comando.bytesAssinatura()) != string(c.bytesAssinatura()) || existente.Comando.Assinatura != c.Assinatura {
			return errors.New("ID já confirmado com outro comando")
		}
		return nil
	}
	if existente, ok := s.pendentes[c.ID]; ok {
		if string(existente.Comando.bytesAssinatura()) != string(c.bytesAssinatura()) || existente.Comando.Assinatura != c.Assinatura {
			return errors.New("idempotência reutilizada com comando diferente")
		}
		return nil
	}
	if err := s.validarComandoSemLock(c); err != nil {
		return err
	}
	recursos, err := s.recursosDoComandoSemLock(c)
	if err != nil {
		return err
	}
	for _, recurso := range recursos {
		if dono := s.bloqueios[recurso]; dono != "" && dono != c.ID {
			return fmt.Errorf("recurso %s já está preparado por outra transação", recurso)
		}
	}
	if duracao <= 0 {
		duracao = 15 * time.Second
	}
	p := pendencia{Comando: c, Recursos: recursos, ExpiraEm: time.Now().Add(duracao)}
	s.pendentes[c.ID] = p
	for _, recurso := range recursos {
		s.bloqueios[recurso] = c.ID
	}
	if err := s.salvarSemLock(); err != nil {
		s.liberarPendenciaSemLock(c.ID)
		return err
	}
	return nil
}

// Proposta expõe o hash que o nó aceita para a preparação, sem aplicar efeitos.
func (s *Store) Proposta(id string) (Registro, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r, ok := s.registros[id]; ok {
		return r, nil
	}
	p, ok := s.pendentes[id]
	if !ok {
		return Registro{}, errors.New("comando não foi preparado neste nó")
	}
	if err := s.validarComandoSemLock(p.Comando); err != nil {
		return Registro{}, err
	}
	anteriores := make(map[string]string, len(p.Recursos))
	for _, recurso := range p.Recursos {
		anteriores[recurso] = s.cabecas[recurso]
	}
	return Registro{Comando: p.Comando, Anteriores: anteriores, Hash: calcularHashRegistro(p.Comando, anteriores), ConfirmadoEm: p.Comando.CriadoEm}, nil
}

func (s *Store) Confirmar(id string) (Registro, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.registros[id]; ok {
		return r, nil
	}
	p, ok := s.pendentes[id]
	if !ok {
		return Registro{}, errors.New("comando não foi preparado neste nó")
	}
	if err := s.validarComandoSemLock(p.Comando); err != nil {
		return Registro{}, err
	}
	anteriores := make(map[string]string, len(p.Recursos))
	for _, recurso := range p.Recursos {
		anteriores[recurso] = s.cabecas[recurso]
	}
	r := Registro{Comando: p.Comando, Anteriores: anteriores, ConfirmadoEm: time.Now().UTC()}
	r.Hash = calcularHashRegistro(r.Comando, r.Anteriores)
	if err := s.aplicarRegistroSemLock(r, false); err != nil {
		return Registro{}, err
	}
	s.liberarPendenciaSemLock(id)
	if err := s.salvarSemLock(); err != nil {
		return Registro{}, err
	}
	return r, nil
}

func (s *Store) Abortar(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, confirmado := s.registros[id]; confirmado {
		return errors.New("comando já confirmado")
	}
	s.liberarPendenciaSemLock(id)
	return s.salvarSemLock()
}

func (s *Store) Importar(r Registro) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existente, ok := s.registros[r.Comando.ID]; ok {
		if existente.Hash != r.Hash {
			return errors.New("registro conflitante com o mesmo ID")
		}
		return nil
	}
	recursos, err := s.validarRegistroSemLock(r, true)
	if err != nil {
		return err
	}
	snap := s.snapshotSemLock(r.Comando.ID)
	snap.Registros = append(snap.Registros, r)
	if err := s.salvarSnapshot(snap); err != nil {
		return err
	}
	if err := s.aplicarValidadoSemLock(r, recursos); err != nil {
		return err
	}
	s.liberarPendenciaSemLock(r.Comando.ID)
	return nil
}

func (s *Store) aplicarRegistroSemLock(r Registro, verificarHash bool) error {
	recursos, err := s.validarRegistroSemLock(r, verificarHash)
	if err != nil {
		return err
	}
	return s.aplicarValidadoSemLock(r, recursos)
}

func (s *Store) validarRegistroSemLock(r Registro, verificarHash bool) ([]string, error) {
	if err := s.validarComandoSemLock(r.Comando); err != nil {
		return nil, err
	}
	recursos, err := s.recursosDoComandoSemLock(r.Comando)
	if err != nil {
		return nil, err
	}
	if verificarHash {
		if r.Hash != calcularHashRegistro(r.Comando, r.Anteriores) {
			return nil, errors.New("hash do registro é inválido")
		}
		for _, recurso := range recursos {
			if r.Anteriores[recurso] != s.cabecas[recurso] {
				return nil, fmt.Errorf("encadeamento inválido no recurso %s", recurso)
			}
		}
	}
	return recursos, nil
}

func (s *Store) aplicarValidadoSemLock(r Registro, recursos []string) error {
	if err := s.executarSemLock(r.Comando); err != nil {
		return err
	}
	s.registros[r.Comando.ID] = r
	s.ordem = append(s.ordem, r.Comando.ID)
	for _, recurso := range recursos {
		s.cabecas[recurso] = r.Hash
	}
	s.nonces[r.Comando.Autor] = r.Comando.Nonce
	return nil
}

func (s *Store) validarComandoSemLock(c Comando) error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Autor) == "" {
		return errors.New("ID e autor são obrigatórios")
	}
	if err := c.VerificarAssinatura(); err != nil {
		return err
	}
	if ultimo := s.nonces[c.Autor]; c.Nonce != ultimo+1 {
		return fmt.Errorf("nonce inválido: esperado %d", ultimo+1)
	}
	if c.Tipo == OperacaoRegistrarIdentidade {
		d, err := DecodificarDados[DadosRegistrarIdentidade](c)
		if err != nil {
			return err
		}
		if d.CarteiraID != c.Autor || d.ChavePublica != c.ChavePublica {
			return errors.New("identidade deve ser autoassinada")
		}
		if _, existe := s.identidades[d.CarteiraID]; existe {
			return errors.New("identidade já registrada")
		}
		if d.Perfil == "no" {
			esperada, autorizado := s.emissores[d.CarteiraID]
			if !autorizado {
				return errors.New("identificador de nó não pertence ao consórcio")
			}
			if esperada != "" && esperada != d.ChavePublica {
				return errors.New("chave do nó diverge da chave fixada")
			}
		}
		return nil
	}
	if chave, ehEmissor := s.emissores[c.Autor]; ehEmissor {
		if chave != c.ChavePublica {
			return errors.New("assinatura não pertence ao nó emissor")
		}
	} else {
		identidade, ok := s.identidades[c.Autor]
		if !ok {
			return errors.New("autor não está registrado no ledger")
		}
		if identidade.ChavePublica != c.ChavePublica {
			return errors.New("chave não pertence ao autor")
		}
	}
	switch c.Tipo {
	case OperacaoEmitirCreditos:
		if !s.noAutorizadoSemLock(c.Autor, c.ChavePublica) {
			return errors.New("somente nó autorizado pode emitir créditos")
		}
		d, err := DecodificarDados[DadosEmitirCreditos](c)
		if err != nil {
			return err
		}
		if d.Valor <= 0 {
			return errors.New("valor de emissão deve ser positivo")
		}
		if strings.TrimSpace(d.Referencia) == "" {
			return errors.New("referência da emissão é obrigatória")
		}
		if _, existe := s.emissoes[d.Referencia]; existe {
			return errors.New("referência de emissão já utilizada")
		}
		if _, ok := s.identidades[d.CarteiraID]; !ok {
			return errors.New("carteira de destino não registrada")
		}
	case OperacaoBloquearEscrow:
		d, err := DecodificarDados[DadosBloquearEscrow](c)
		if err != nil {
			return err
		}
		if d.PassageiroID != c.Autor {
			return errors.New("somente o passageiro pode autorizar o escrow")
		}
		if _, ok := s.escrows[d.EscrowID]; ok {
			return errors.New("escrow já existe")
		}
		total := int64(0)
		for _, b := range d.Beneficiarios {
			if d.PrimeiraSaida != nil {
				if _, iniciada := s.viagens[b.EmpresaID+"/"+caronaDoTrecho(b.TrechoID)]; iniciada {
					return errors.New("uma das caronas já foi iniciada")
				}
			}
			if b.Valor <= 0 {
				return errors.New("pagamento de trecho deve ser positivo")
			}
			if _, ok := s.identidades[b.CarteiraID]; !ok {
				return fmt.Errorf("beneficiário %s não registrado", b.CarteiraID)
			}
			total += b.Valor
		}
		if total <= 0 {
			return errors.New("escrow sem beneficiários")
		}
		if s.saldos[c.Autor].Disponivel < total {
			return errors.New("saldo insuficiente")
		}
	case OperacaoLiquidarEscrow:
		if !s.noAutorizadoSemLock(c.Autor, c.ChavePublica) {
			return errors.New("conclusão da viagem exige nó autorizado")
		}
		d, err := DecodificarDados[DadosLiquidarEscrow](c)
		if err != nil {
			return err
		}
		esc, ok := s.escrows[d.EscrowID]
		if !ok || esc.Status != EscrowBloqueado {
			return errors.New("escrow não está bloqueado")
		}
		if esc.PrimeiraSaida != nil {
			return errors.New("a liquidação ocorre com a conclusão de todas as caronas")
		}
	case OperacaoCancelarEscrow:
		d, err := DecodificarDados[DadosCancelarEscrow](c)
		if err != nil {
			return err
		}
		esc, ok := s.escrows[d.EscrowID]
		if !ok || esc.Status != EscrowBloqueado {
			return errors.New("escrow não está bloqueado")
		}
		if s.escrowTemEmbarqueSemLock(esc) {
			return errors.New("escrow possui embarque confirmado e não pode ser cancelado")
		}
		if c.Autor != esc.PassageiroID {
			if !s.noAutorizadoSemLock(c.Autor, c.ChavePublica) {
				return errors.New("cancelamento não autorizado")
			}
		}
		if d.Modalidade != "" && d.Modalidade != "passageiro" && d.Modalidade != "integral" {
			return errors.New("modalidade de cancelamento inválida")
		}
		if esc.PrimeiraSaida != nil && d.Modalidade == "" {
			return errors.New("a rede deve calcular o cancelamento")
		}
		if esc.EmpresaPagadora != "" && c.Autor != "node:"+esc.EmpresaPagadora {
			return errors.New("cancelamento exige a assinatura da empresa responsável pela reserva")
		}
		if d.Modalidade == "integral" && !s.noAutorizadoSemLock(c.Autor, c.ChavePublica) {
			return errors.New("estorno integral exige nó autorizado")
		}
		devolucao, retencoes, _ := cancelamento(esc, d, c.CriadoEm)
		retido := int64(0)
		for _, retencao := range retencoes {
			if retencao.Valor <= 0 {
				return errors.New("retenção deve ser positiva")
			}
			if _, ok := s.identidades[retencao.CarteiraID]; !ok {
				return errors.New("beneficiário da retenção não registrado")
			}
			retido += retencao.Valor
		}
		if devolucao < 0 || devolucao+retido != esc.ValorTotal {
			return errors.New("devolução e retenção não fecham o valor do escrow")
		}
	case OperacaoRegistrarViagem:
		d, err := DecodificarDados[DadosRegistrarViagem](c)
		if err != nil {
			return err
		}
		if d.ViagemID == "" || d.EmpresaID == "" || d.CaronaID == "" {
			return errors.New("identificação da viagem é obrigatória")
		}
		if len(d.Participacoes) == 0 && len(d.Ausentes) == 0 {
			return errors.New("a viagem precisa registrar ao menos um passageiro presente")
		}
		identidade, ok := s.identidades[c.Autor]
		if !ok || identidade.Perfil != "motorista" {
			return errors.New("somente motorista registrado pode iniciar viagem")
		}
		chaveViagem := d.EmpresaID + "/" + d.CaronaID
		if _, existe := s.viagens[chaveViagem]; existe {
			return errors.New("carona já foi iniciada")
		}
		vistos := map[string]bool{}
		for _, p := range d.Participacoes {
			chave := p.EscrowID + "|" + p.ItinerarioID + "|" + p.PassageiroID
			if p.EscrowID == "" || p.ItinerarioID == "" || p.PassageiroID == "" || vistos[chave] {
				return errors.New("participação de viagem inválida ou repetida")
			}
			vistos[chave] = true
			esc, existe := s.escrows[p.EscrowID]
			if !existe || esc.Status != EscrowBloqueado || esc.ItinerarioID != p.ItinerarioID || esc.PassageiroID != p.PassageiroID {
				return errors.New("passageiro não possui escrow bloqueado para o itinerário")
			}
			if !motoristaAtendeCarona(esc, c.Autor, d.EmpresaID, d.CaronaID) {
				return errors.New("motorista não participa do itinerário informado")
			}
			for _, b := range esc.Beneficiarios {
				if b.EmpresaID == d.EmpresaID && caronaDoTrecho(b.TrechoID) == d.CaronaID && b.CarteiraID == c.Autor && b.HashEmbarque != "" && HashCodigoEmbarque(p.CodigoEmbarque) != b.HashEmbarque {
					return errors.New("código de embarque inválido")
				}
			}
		}
		return s.validarAusencias(c, d)
	case OperacaoConcluirCarona:
		d, err := DecodificarDados[DadosConcluirCarona](c)
		if err != nil {
			return err
		}
		v, ok := s.viagens[d.EmpresaID+"/"+d.CaronaID]
		if !ok || v.MotoristaID != c.Autor || v.ConcluidaEm != nil || c.CriadoEm.Before(v.IniciadaEm) {
			return errors.New("somente o motorista pode concluir uma carona iniciada")
		}
	case OperacaoRegistrarReputacao:
		d, err := DecodificarDados[DadosReputacao](c)
		if err != nil {
			return err
		}
		if d.EventoID == "" || d.AlvoID == "" || d.ItinerarioID == "" {
			return errors.New("evento reputacional incompleto")
		}
		if d.Tipo == "avaliacao" && (d.Nota < 1 || d.Nota > 5) {
			return errors.New("nota deve ficar entre 1 e 5")
		}
		if _, ok := s.identidades[d.AlvoID]; !ok {
			return errors.New("alvo não registrado")
		}
		if !s.participouItinerarioSemLock(c.Autor, d.AlvoID, d.ItinerarioID) {
			return errors.New("autor e alvo não participaram do itinerário informado")
		}
		return s.validarReputacao(c, d)
	default:
		return errors.New("tipo de operação desconhecido")
	}
	return nil
}

func (s *Store) noAutorizadoSemLock(autor, chave string) bool {
	if esperada, ok := s.emissores[autor]; ok && esperada == chave {
		return true
	}
	identidade, ok := s.identidades[autor]
	return ok && identidade.Perfil == "no" && identidade.ChavePublica == chave
}

func (s *Store) recursosDoComandoSemLock(c Comando) ([]string, error) {
	set := map[string]bool{"autor:" + c.Autor: true}
	add := func(v string) {
		if v != "" {
			set[v] = true
		}
	}
	switch c.Tipo {
	case OperacaoRegistrarIdentidade:
		d, e := DecodificarDados[DadosRegistrarIdentidade](c)
		if e != nil {
			return nil, e
		}
		add("carteira:" + d.CarteiraID)
	case OperacaoEmitirCreditos:
		d, e := DecodificarDados[DadosEmitirCreditos](c)
		if e != nil {
			return nil, e
		}
		add("carteira:" + d.CarteiraID)
		add("emissao:" + d.Referencia)
	case OperacaoBloquearEscrow:
		d, e := DecodificarDados[DadosBloquearEscrow](c)
		if e != nil {
			return nil, e
		}
		add("escrow:" + d.EscrowID)
		add("carteira:" + d.PassageiroID)
		for _, b := range d.Beneficiarios {
			add("carteira:" + b.CarteiraID)
			if d.PrimeiraSaida != nil {
				add("viagem:" + b.EmpresaID + "/" + caronaDoTrecho(b.TrechoID))
			}
		}
	case OperacaoLiquidarEscrow:
		d, e := DecodificarDados[DadosLiquidarEscrow](c)
		if e != nil {
			return nil, e
		}
		add("escrow:" + d.EscrowID)
		if esc, ok := s.escrows[d.EscrowID]; ok {
			add("carteira:" + esc.PassageiroID)
			for _, b := range esc.Beneficiarios {
				add("carteira:" + b.CarteiraID)
			}
		}
	case OperacaoCancelarEscrow:
		d, e := DecodificarDados[DadosCancelarEscrow](c)
		if e != nil {
			return nil, e
		}
		add("escrow:" + d.EscrowID)
		if esc, ok := s.escrows[d.EscrowID]; ok {
			add("carteira:" + esc.PassageiroID)
		}
		esc := s.escrows[d.EscrowID]
		_, retencoes, tardio := cancelamento(esc, d, c.CriadoEm)
		if tardio {
			add("reputacao:" + esc.PassageiroID)
		}
		for _, retencao := range retencoes {
			add("carteira:" + retencao.CarteiraID)
		}
	case OperacaoRegistrarViagem:
		d, e := DecodificarDados[DadosRegistrarViagem](c)
		if e != nil {
			return nil, e
		}
		add("viagem:" + d.EmpresaID + "/" + d.CaronaID)
		for _, p := range d.Participacoes {
			add("escrow:" + p.EscrowID)
			add("itinerario:" + p.ItinerarioID)
		}
		for _, id := range d.Ausentes {
			esc := s.escrows[id]
			add("escrow:" + id)
			add("carteira:" + esc.PassageiroID)
			add("reputacao:" + esc.PassageiroID)
		}
	case OperacaoConcluirCarona:
		d, e := DecodificarDados[DadosConcluirCarona](c)
		if e != nil {
			return nil, e
		}
		chave := d.EmpresaID + "/" + d.CaronaID
		add("viagem:" + chave)
		for _, p := range s.viagens[chave].Participacoes {
			esc := s.escrows[p.EscrowID]
			add("escrow:" + esc.ID)
			add("carteira:" + esc.PassageiroID)
			for _, b := range esc.Beneficiarios {
				add("carteira:" + b.CarteiraID)
			}
		}
	case OperacaoRegistrarReputacao:
		d, e := DecodificarDados[DadosReputacao](c)
		if e != nil {
			return nil, e
		}
		add("reputacao:" + d.AlvoID)
		add("evento:" + d.EventoID)
	default:
		return nil, errors.New("tipo de operação desconhecido")
	}
	lista := make([]string, 0, len(set))
	for v := range set {
		lista = append(lista, v)
	}
	sort.Strings(lista)
	return lista, nil
}

func (s *Store) executarSemLock(c Comando) error {
	switch c.Tipo {
	case OperacaoRegistrarIdentidade:
		d, _ := DecodificarDados[DadosRegistrarIdentidade](c)
		s.identidades[d.CarteiraID] = Identidade{CarteiraID: d.CarteiraID, ChavePublica: d.ChavePublica, EmpresaID: d.EmpresaID, Perfil: d.Perfil}
		if d.Perfil == "no" && s.emissores[d.CarteiraID] == "" {
			s.emissores[d.CarteiraID] = d.ChavePublica
		}
	case OperacaoEmitirCreditos:
		d, _ := DecodificarDados[DadosEmitirCreditos](c)
		saldo := s.saldos[d.CarteiraID]
		saldo.Disponivel += d.Valor
		s.saldos[d.CarteiraID] = saldo
		s.emissoes[d.Referencia] = d
	case OperacaoBloquearEscrow:
		d, _ := DecodificarDados[DadosBloquearEscrow](c)
		total := int64(0)
		for _, b := range d.Beneficiarios {
			total += b.Valor
		}
		saldo := s.saldos[d.PassageiroID]
		saldo.Disponivel -= total
		saldo.Bloqueado += total
		s.saldos[d.PassageiroID] = saldo
		s.escrows[d.EscrowID] = Escrow{ID: d.EscrowID, ItinerarioID: d.ItinerarioID, PassageiroID: d.PassageiroID, ValorTotal: total, Beneficiarios: append([]Beneficiario(nil), d.Beneficiarios...), Status: EscrowBloqueado, CriadoEm: c.CriadoEm, EmpresaPagadora: d.EmpresaPagadora, PrimeiraSaida: d.PrimeiraSaida}
	case OperacaoLiquidarEscrow:
		d, _ := DecodificarDados[DadosLiquidarEscrow](c)
		esc := s.escrows[d.EscrowID]
		saldo := s.saldos[esc.PassageiroID]
		saldo.Bloqueado -= esc.ValorTotal
		s.saldos[esc.PassageiroID] = saldo
		for _, b := range esc.Beneficiarios {
			dest := s.saldos[b.CarteiraID]
			dest.Disponivel += b.Valor
			s.saldos[b.CarteiraID] = dest
		}
		agora := c.CriadoEm
		esc.Status = EscrowLiquidado
		esc.FinalizadoEm = &agora
		s.escrows[esc.ID] = esc
	case OperacaoCancelarEscrow:
		d, _ := DecodificarDados[DadosCancelarEscrow](c)
		esc := s.escrows[d.EscrowID]
		devolucao, retencoes, tardio := cancelamento(esc, d, c.CriadoEm)
		s.resolverEscrow(esc, c.CriadoEm, devolucao, retencoes, EscrowCancelado)
		if tardio {
			s.reputacao = append(s.reputacao, EventoReputacao{ID: c.ID, ItinerarioID: esc.ItinerarioID, AutorID: c.Autor, AlvoID: esc.PassageiroID, Tipo: "cancelamento_tardio", CriadoEm: c.CriadoEm})
		}
	case OperacaoRegistrarViagem:
		d, _ := DecodificarDados[DadosRegistrarViagem](c)
		chave := d.EmpresaID + "/" + d.CaronaID
		s.viagens[chave] = EventoViagem{ID: d.ViagemID, EmpresaID: d.EmpresaID, CaronaID: d.CaronaID, MotoristaID: c.Autor, Participacoes: append([]ParticipacaoViagem(nil), d.Participacoes...), IniciadaEm: c.CriadoEm}
		for _, id := range d.Ausentes {
			esc := s.escrows[id]
			s.reputacao = append(s.reputacao, EventoReputacao{ID: c.ID + "/" + id, ItinerarioID: esc.ItinerarioID, AutorID: c.Autor, AlvoID: esc.PassageiroID, Tipo: "ausencia_embarque", CriadoEm: c.CriadoEm})
			s.resolverEscrow(esc, c.CriadoEm, esc.ValorTotal, nil, EscrowCancelado)
			finalizado := s.escrows[id]
			finalizado.MotivoFinalizacao = "ausencia_embarque"
			s.escrows[id] = finalizado
		}
	case OperacaoConcluirCarona:
		d, _ := DecodificarDados[DadosConcluirCarona](c)
		chave := d.EmpresaID + "/" + d.CaronaID
		v := s.viagens[chave]
		v.ConcluidaEm = &c.CriadoEm
		s.viagens[chave] = v
		for _, p := range v.Participacoes {
			if s.prontoParaLiquidar(p.EscrowID) {
				esc := s.escrows[p.EscrowID]
				s.resolverEscrow(esc, c.CriadoEm, 0, esc.Beneficiarios, EscrowLiquidado)
			}
		}
	case OperacaoRegistrarReputacao:
		d, _ := DecodificarDados[DadosReputacao](c)
		s.reputacao = append(s.reputacao, EventoReputacao{ID: d.EventoID, ItinerarioID: d.ItinerarioID, AutorID: c.Autor, AlvoID: d.AlvoID, Tipo: d.Tipo, Nota: d.Nota, Descricao: d.Descricao, CriadoEm: c.CriadoEm})
	}
	return nil
}

func (s *Store) participouItinerarioSemLock(autor, alvo, itinerario string) bool {
	for _, e := range s.escrows {
		if e.ItinerarioID != itinerario {
			continue
		}
		autorOK := e.PassageiroID == autor
		alvoOK := e.PassageiroID == alvo
		for _, b := range e.Beneficiarios {
			autorOK = autorOK || b.CarteiraID == autor
			alvoOK = alvoOK || b.CarteiraID == alvo
		}
		return autorOK && alvoOK && autor != alvo
	}
	return false
}

func motoristaAtendeCarona(esc Escrow, motoristaID, empresaID, caronaID string) bool {
	for _, b := range esc.Beneficiarios {
		if b.CarteiraID == motoristaID && b.EmpresaID == empresaID && caronaDoTrecho(b.TrechoID) == caronaID {
			return true
		}
	}
	return false
}

func caronaDoTrecho(trechoID string) string {
	if indice := strings.LastIndex(trechoID, "/"); indice > 0 {
		return trechoID[:indice]
	}
	return trechoID
}

func (s *Store) escrowTemEmbarqueSemLock(esc Escrow) bool {
	for _, viagem := range s.viagens {
		for _, p := range viagem.Participacoes {
			if p.EscrowID == esc.ID && p.ItinerarioID == esc.ItinerarioID && p.PassageiroID == esc.PassageiroID {
				return true
			}
		}
	}
	return false
}

func (s *Store) liberarPendenciaSemLock(id string) {
	p, ok := s.pendentes[id]
	if !ok {
		return
	}
	for _, r := range p.Recursos {
		if s.bloqueios[r] == id {
			delete(s.bloqueios, r)
		}
	}
	delete(s.pendentes, id)
}

func (s *Store) salvarSemLock() error {
	return s.salvarSnapshot(s.snapshotSemLock(""))
}

func (s *Store) snapshotSemLock(ignorarPendencia string) snapshot {
	snap := snapshot{}
	for _, id := range s.ordem {
		snap.Registros = append(snap.Registros, s.registros[id])
	}
	for id, p := range s.pendentes {
		if id != ignorarPendencia {
			snap.Pendentes = append(snap.Pendentes, p)
		}
	}
	return snap
}

func (s *Store) salvarSnapshot(snap snapshot) error {
	if s.caminho == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.caminho), 0o755); err != nil {
		return err
	}
	brutos, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.caminho + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(brutos); err == nil {
		err = f.Sync()
	}
	fe := f.Close()
	if err == nil {
		err = fe
	}
	if err != nil {
		return err
	}
	return substituirArquivo(tmp, s.caminho)
}

func substituirArquivo(tmp, destino string) error {
	backup := destino + ".bak"
	_ = os.Remove(backup)
	if _, err := os.Stat(destino); err == nil {
		if err := os.Rename(destino, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, destino); err != nil {
		_ = os.Rename(backup, destino)
		return err
	}
	_ = os.Remove(backup)
	return nil
}

func (s *Store) Saldo(carteira string) Saldo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.saldos[carteira]
}
func (s *Store) Emissao(referencia string) (DadosEmitirCreditos, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dados, ok := s.emissoes[referencia]
	return dados, ok
}
func (s *Store) Escrow(id string) (Escrow, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.escrows[id]
	return e, ok
}
func (s *Store) Viagem(empresaID, caronaID string) (EventoViagem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.viagens[empresaID+"/"+caronaID]
	return v, ok
}
func (s *Store) Viagens() []EventoViagem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lista := make([]EventoViagem, 0, len(s.viagens))
	for _, viagem := range s.viagens {
		lista = append(lista, viagem)
	}
	sort.Slice(lista, func(i, j int) bool {
		if lista[i].EmpresaID == lista[j].EmpresaID {
			return lista[i].CaronaID < lista[j].CaronaID
		}
		return lista[i].EmpresaID < lista[j].EmpresaID
	})
	return lista
}
func (s *Store) PassageirosDaCarona(empresaID, caronaID, motoristaID string) []PassageiroCarona {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lista := []PassageiroCarona{}
	for _, esc := range s.escrows {
		if esc.Status != EscrowBloqueado {
			continue
		}
		for _, b := range esc.Beneficiarios {
			if b.CarteiraID == motoristaID && b.EmpresaID == empresaID && caronaDoTrecho(b.TrechoID) == caronaID && b.HashEmbarque != "" {
				lista = append(lista, PassageiroCarona{ItinerarioID: esc.ItinerarioID, PassageiroID: esc.PassageiroID, EscrowID: esc.ID, HashEmbarque: b.HashEmbarque})
				break
			}
		}
	}
	sort.Slice(lista, func(i, j int) bool {
		if lista[i].PassageiroID == lista[j].PassageiroID {
			return lista[i].EscrowID < lista[j].EscrowID
		}
		return lista[i].PassageiroID < lista[j].PassageiroID
	})
	return lista
}
func (s *Store) ProntoParaLiquidar(escrowID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.prontoParaLiquidar(escrowID)
}

func (s *Store) prontoParaLiquidar(escrowID string) bool {
	esc, ok := s.escrows[escrowID]
	if !ok || esc.Status != EscrowBloqueado {
		return false
	}
	for _, b := range esc.Beneficiarios {
		viagem, ok := s.viagens[b.EmpresaID+"/"+caronaDoTrecho(b.TrechoID)]
		if !ok || viagem.ConcluidaEm == nil {
			return false
		}
		presente := false
		for _, p := range viagem.Participacoes {
			if p.EscrowID == esc.ID && p.ItinerarioID == esc.ItinerarioID && p.PassageiroID == esc.PassageiroID {
				presente = true
				break
			}
		}
		if !presente {
			return false
		}
	}
	return true
}
func (s *Store) Registros() []Registro {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r := make([]Registro, 0, len(s.ordem))
	for _, id := range s.ordem {
		r = append(r, s.registros[id])
	}
	return r
}
func (s *Store) Reputacao(alvo string) []EventoReputacao {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var r []EventoReputacao
	for _, e := range s.reputacao {
		if e.AlvoID == alvo {
			r = append(r, e)
		}
	}
	return r
}
func (s *Store) Nonce(autor string) uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nonces[autor]
}
func (s *Store) Identidade(id string) (Identidade, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.identidades[id]
	return v, ok
}
func (s *Store) Auditar() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	replay := novoStore("", s.emissores)
	for _, id := range s.ordem {
		if err := replay.aplicarRegistroSemLock(s.registros[id], true); err != nil {
			return fmt.Errorf("registro %s inválido: %w", id, err)
		}
	}
	return nil
}

// ReproduzirHistorico valida os registros recebidos e reconstrói o estado em memória.
func ReproduzirHistorico(registros []Registro, emissores map[string]string) (*Store, error) {
	store := novoStore("", emissores)
	for _, registro := range registros {
		if err := store.aplicarRegistroSemLock(registro, true); err != nil {
			return nil, fmt.Errorf("registro %s: %w", registro.Comando.ID, err)
		}
	}
	return store, nil
}
