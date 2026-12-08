package ledger

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type TipoOperacao string

const (
	OperacaoRegistrarIdentidade TipoOperacao = "registrar_identidade"
	OperacaoEmitirCreditos      TipoOperacao = "emitir_creditos"
	OperacaoBloquearEscrow      TipoOperacao = "bloquear_escrow"
	OperacaoLiquidarEscrow      TipoOperacao = "liquidar_escrow"
	OperacaoCancelarEscrow      TipoOperacao = "cancelar_escrow"
	OperacaoRegistrarViagem     TipoOperacao = "registrar_viagem"
	OperacaoConcluirCarona      TipoOperacao = "concluir_carona"
	OperacaoRegistrarReputacao  TipoOperacao = "registrar_reputacao"
)

const (
	EscrowBloqueado = "bloqueado"
	EscrowLiquidado = "liquidado"
	EscrowCancelado = "cancelado"
)

type Comando struct {
	ID           string          `json:"id"`
	Tipo         TipoOperacao    `json:"tipo"`
	Autor        string          `json:"autor"`
	ChavePublica string          `json:"chave_publica"`
	Nonce        uint64          `json:"nonce"`
	CriadoEm     time.Time       `json:"criado_em"`
	Dados        json.RawMessage `json:"dados"`
	Assinatura   string          `json:"assinatura"`
}

type Registro struct {
	Comando      Comando           `json:"comando"`
	Anteriores   map[string]string `json:"anteriores"`
	Hash         string            `json:"hash"`
	ConfirmadoEm time.Time         `json:"confirmado_em"`
	Votos        map[string]string `json:"votos,omitempty"`
}

type Saldo struct {
	Disponivel int64 `json:"disponivel"`
	Bloqueado  int64 `json:"bloqueado"`
}

type Beneficiario struct {
	CarteiraID   string `json:"carteira_id"`
	Valor        int64  `json:"valor"`
	EmpresaID    string `json:"empresa_id,omitempty"`
	TrechoID     string `json:"trecho_id,omitempty"`
	HashEmbarque string `json:"hash_embarque,omitempty"`
}

type Escrow struct {
	ID                string         `json:"id"`
	ItinerarioID      string         `json:"itinerario_id"`
	PassageiroID      string         `json:"passageiro_id"`
	ValorTotal        int64          `json:"valor_total"`
	Beneficiarios     []Beneficiario `json:"beneficiarios"`
	Status            string         `json:"status"`
	CriadoEm          time.Time      `json:"criado_em"`
	FinalizadoEm      *time.Time     `json:"finalizado_em,omitempty"`
	EmpresaPagadora   string         `json:"empresa_pagadora,omitempty"`
	PrimeiraSaida     *time.Time     `json:"primeira_saida,omitempty"`
	MotivoFinalizacao string         `json:"motivo_finalizacao,omitempty"`
}

type EventoReputacao struct {
	ID           string    `json:"id"`
	ItinerarioID string    `json:"itinerario_id"`
	AutorID      string    `json:"autor_id"`
	AlvoID       string    `json:"alvo_id"`
	Tipo         string    `json:"tipo"`
	Nota         int       `json:"nota,omitempty"`
	Descricao    string    `json:"descricao,omitempty"`
	CriadoEm     time.Time `json:"criado_em"`
}

// ParticipacaoViagem identifica quem realmente embarcou em um itinerário.
// O motorista registra somente carteiras que possuam escrow para sua carona.
type ParticipacaoViagem struct {
	ItinerarioID   string `json:"itinerario_id"`
	PassageiroID   string `json:"passageiro_id"`
	EscrowID       string `json:"escrow_id"`
	CodigoEmbarque string `json:"codigo_embarque,omitempty"`
}

type EventoViagem struct {
	ID            string               `json:"id"`
	EmpresaID     string               `json:"empresa_id"`
	CaronaID      string               `json:"carona_id"`
	MotoristaID   string               `json:"motorista_id"`
	Participacoes []ParticipacaoViagem `json:"participacoes"`
	IniciadaEm    time.Time            `json:"iniciada_em"`
	ConcluidaEm   *time.Time           `json:"concluida_em,omitempty"`
}

type PassageiroCarona struct {
	ItinerarioID string `json:"itinerario_id"`
	PassageiroID string `json:"passageiro_id"`
	EscrowID     string `json:"escrow_id"`
	HashEmbarque string `json:"hash_embarque"`
}

type DadosRegistrarIdentidade struct {
	CarteiraID   string `json:"carteira_id"`
	ChavePublica string `json:"chave_publica"`
	EmpresaID    string `json:"empresa_id"`
	Perfil       string `json:"perfil"`
}

type DadosEmitirCreditos struct {
	CarteiraID string `json:"carteira_id"`
	Valor      int64  `json:"valor"`
	Motivo     string `json:"motivo"`
	Referencia string `json:"referencia"`
}

type DadosBloquearEscrow struct {
	EscrowID        string         `json:"escrow_id"`
	ItinerarioID    string         `json:"itinerario_id"`
	PassageiroID    string         `json:"passageiro_id"`
	Beneficiarios   []Beneficiario `json:"beneficiarios"`
	EmpresaPagadora string         `json:"empresa_pagadora,omitempty"`
	PrimeiraSaida   *time.Time     `json:"primeira_saida,omitempty"`
}

type DadosLiquidarEscrow struct {
	EscrowID string `json:"escrow_id"`
}

type DadosCancelarEscrow struct {
	EscrowID   string         `json:"escrow_id"`
	Devolucao  int64          `json:"devolucao"`
	Retencoes  []Beneficiario `json:"retencoes,omitempty"`
	Motivo     string         `json:"motivo"`
	Modalidade string         `json:"modalidade,omitempty"`
}

type DadosRegistrarViagem struct {
	ViagemID          string               `json:"viagem_id"`
	EmpresaID         string               `json:"empresa_id"`
	CaronaID          string               `json:"carona_id"`
	Participacoes     []ParticipacaoViagem `json:"participacoes"`
	Ausentes          []string             `json:"ausentes,omitempty"`
	ConferirEmbarques bool                 `json:"conferir_embarques,omitempty"`
}

type DadosConcluirCarona struct {
	EmpresaID string `json:"empresa_id"`
	CaronaID  string `json:"carona_id"`
}

type Repasse struct {
	EscrowID         string    `json:"escrow_id"`
	EmpresaPagadora  string    `json:"empresa_pagadora"`
	EmpresaMotorista string    `json:"empresa_motorista"`
	MotoristaID      string    `json:"motorista_id"`
	TrechoID         string    `json:"trecho_id"`
	Valor            int64     `json:"valor"`
	RealizadoEm      time.Time `json:"realizado_em"`
}

type DadosReputacao struct {
	EventoID     string `json:"evento_id"`
	ItinerarioID string `json:"itinerario_id"`
	AlvoID       string `json:"alvo_id"`
	Tipo         string `json:"tipo"`
	Nota         int    `json:"nota,omitempty"`
	Descricao    string `json:"descricao,omitempty"`
}

type Identidade struct {
	CarteiraID   string `json:"carteira_id"`
	ChavePublica string `json:"chave_publica"`
	EmpresaID    string `json:"empresa_id"`
	Perfil       string `json:"perfil"`
}

type ParDeChaves struct {
	Publica string `json:"publica"`
	Privada string `json:"privada"`
}

// GerarParDeChaves gera um novo par de chaves criptográficas Ed25519, retornando a chave pública e a chave privada codificadas em base64.
func GerarParDeChaves() (ParDeChaves, error) {
	publica, privada, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return ParDeChaves{}, err
	}
	return ParDeChaves{
		Publica: base64.StdEncoding.EncodeToString(publica),
		Privada: base64.StdEncoding.EncodeToString(privada),
	}, nil
}

func NovoID(prefixo string) (string, error) {
	// gera um novo ID único com o prefixo especificado, usando 16 bytes aleatórios codificados em hexadecimal.
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return prefixo + "-" + hex.EncodeToString(bytes), nil
}

func CarteiraIDDaChave(chavePublica string) string {
	// calcula o hash SHA256 da chave pública e retorna os primeiros 12 bytes codificados em hexadecimal, prefixados com "wallet-".
	soma := sha256.Sum256([]byte(chavePublica))
	return "wallet-" + hex.EncodeToString(soma[:12])
}

func NovoComandoAssinado(tipo TipoOperacao, autor string, nonce uint64, dados any, chaves ParDeChaves) (Comando, error) {
	// cria um novo comando com os dados especificados, assinando-o com a chave privada fornecida.
	id, err := NovoID("ldg")
	if err != nil {
		return Comando{}, err
	}
	brutos, err := json.Marshal(dados)
	if err != nil {
		return Comando{}, err
	}
	cmd := Comando{ID: id, Tipo: tipo, Autor: autor, ChavePublica: chaves.Publica, Nonce: nonce, CriadoEm: time.Now().UTC(), Dados: brutos}
	privada, err := base64.StdEncoding.DecodeString(chaves.Privada)
	if err != nil || len(privada) != ed25519.PrivateKeySize {
		return Comando{}, errors.New("chave privada Ed25519 inválida")
	}
	cmd.Assinatura = base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(privada), cmd.bytesAssinatura()))
	return cmd, nil
}

func (c Comando) bytesAssinatura() []byte {
	type canonico struct {
		ID           string          `json:"id"`
		Tipo         TipoOperacao    `json:"tipo"`
		Autor        string          `json:"autor"`
		ChavePublica string          `json:"chave_publica"`
		Nonce        uint64          `json:"nonce"`
		CriadoEm     time.Time       `json:"criado_em"`
		Dados        json.RawMessage `json:"dados"`
	}
	brutos, _ := json.Marshal(canonico{c.ID, c.Tipo, c.Autor, c.ChavePublica, c.Nonce, c.CriadoEm.UTC(), c.Dados})
	return brutos
}

func (c Comando) VerificarAssinatura() error {
	publica, err := base64.StdEncoding.DecodeString(c.ChavePublica)
	if err != nil || len(publica) != ed25519.PublicKeySize {
		return errors.New("chave pública Ed25519 inválida")
	}
	assinatura, err := base64.StdEncoding.DecodeString(c.Assinatura)
	if err != nil || len(assinatura) != ed25519.SignatureSize {
		return errors.New("assinatura Ed25519 inválida")
	}
	if !ed25519.Verify(ed25519.PublicKey(publica), c.bytesAssinatura(), assinatura) {
		return errors.New("assinatura não corresponde ao comando")
	}
	return nil
}

func calcularHashRegistro(comando Comando, anteriores map[string]string) string {
	chaves := make([]string, 0, len(anteriores))
	for chave := range anteriores {
		chaves = append(chaves, chave)
	}
	sort.Strings(chaves)
	partes := []string{string(comando.bytesAssinatura()), comando.Assinatura}
	for _, chave := range chaves {
		partes = append(partes, chave+"="+anteriores[chave])
	}
	soma := sha256.Sum256([]byte(strings.Join(partes, "\n")))
	return hex.EncodeToString(soma[:])
}

func DecodificarDados[T any](c Comando) (T, error) {
	var dados T
	if err := json.Unmarshal(c.Dados, &dados); err != nil {
		return dados, fmt.Errorf("dados inválidos para %s: %w", c.Tipo, err)
	}
	return dados, nil
}
