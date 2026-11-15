package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"vaijunto/comum"
	"vaijunto/ledger"
)

// Estado mantém os dados do servidor, incluindo usuários, sessões e reservas.
func (e *Estado) adicionarUsuario(nome, login, senha, perfil string) { // Adiciona um novo usuário ao estado, normalizando o login e armazenando o hash da senha.
	login = strings.ToLower(strings.TrimSpace(login))
	hash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	if err != nil {
		panic("bcrypt indisponível: " + err.Error())
	}
	e.usuarios[login] = usuario{
		Nome:      nome,
		Login:     login,
		SenhaHash: string(hash),
		Perfil:    perfil,
	}
}

// Cadastrar normaliza o usuário e verifica duplicidade com a trava ativa.
// Dois cadastros simultâneos não podem passar com o mesmo nome de acesso.
func (e *Estado) Cadastrar(dados comum.CadastroDados) error {
	nome := strings.TrimSpace(dados.Nome)
	login := strings.ToLower(strings.TrimSpace(dados.Usuario))
	if len(nome) < 2 {
		return errors.New("informe um nome válido")
	}
	if len(login) < 3 || strings.ContainsAny(login, " \t\r\n") {
		return errors.New("o usuário deve ter pelo menos 3 caracteres e não pode conter espaços")
	}
	if len(dados.Senha) < 4 {
		return errors.New("a senha deve ter pelo menos 4 caracteres")
	}
	if dados.Perfil != comum.PerfilMotorista && dados.Perfil != comum.PerfilPassageiro {
		return errors.New("perfil inválido")
	}
	carteiraID, chavePublica := "", ""
	if e.ledger != nil {
		identidade, err := ledger.DecodificarDados[ledger.DadosRegistrarIdentidade](dados.Identidade)
		if err != nil || dados.Identidade.Tipo != ledger.OperacaoRegistrarIdentidade {
			return errors.New("identidade criptográfica do ledger é obrigatória")
		}
		if err := dados.Identidade.VerificarAssinatura(); err != nil {
			return fmt.Errorf("identidade criptográfica inválida: %w", err)
		}
		if identidade.CarteiraID != dados.Identidade.Autor || identidade.ChavePublica != dados.Identidade.ChavePublica || identidade.Perfil != dados.Perfil || identidade.CarteiraID != ledger.CarteiraIDDaChave(identidade.ChavePublica) {
			return errors.New("identidade do ledger não corresponde ao cadastro")
		}
		carteiraID, chavePublica = identidade.CarteiraID, identidade.ChavePublica
	}

	e.mutex.Lock()
	if _, existe := e.usuarios[login]; existe {
		e.mutex.Unlock()
		return errors.New("este usuário já está cadastrado")
	}

	e.adicionarUsuario(nome, login, dados.Senha, dados.Perfil) // Adiciona o usuário ao estado, normalizando o login e armazenando o hash da senha
	u := e.usuarios[login]
	u.CarteiraID, u.ChavePublica = carteiraID, chavePublica
	e.usuarios[login] = u
	// Se não ficou salvo, não deixa uma conta que só existe até o próximo reinício.
	if err := e.salvarUsuariosSemLock(); err != nil {
		delete(e.usuarios, login)
		e.mutex.Unlock()
		registrar("CADASTRO usuario=%s perfil=%s resultado=falha_salvar", login, dados.Perfil)
		return errors.New("não foi possível salvar o cadastro")
	}
	e.mutex.Unlock()
	if e.ledger != nil {
		if _, err := e.ledger.Submeter(dados.Identidade); err != nil {
			e.mutex.Lock()
			delete(e.usuarios, login)
			_ = e.salvarUsuariosSemLock()
			e.mutex.Unlock()
			return fmt.Errorf("não foi possível registrar a identidade no ledger: %w", err)
		}
		if dados.Perfil == comum.PerfilPassageiro {
			e.ledger.garantirIdentidadeNo()
			comando, erro := e.ledger.NovoComandoNo(ledger.OperacaoEmitirCreditos, ledger.DadosEmitirCreditos{CarteiraID: carteiraID, Valor: 100000, Motivo: "crédito inicial de demonstração"})
			if erro != nil {
				return fmt.Errorf("conta criada, mas a emissão inicial falhou: %w", erro)
			}
			if _, erro = e.ledger.Submeter(comando); erro != nil {
				return fmt.Errorf("conta criada, mas os créditos iniciais não alcançaram quórum: %w", erro)
			}
		}
	}
	registrar("CADASTRO usuario=%s perfil=%s resultado=sucesso", login, dados.Perfil)
	return nil
}

func (e *Estado) Login(login, senha string) (comum.LoginResposta, error) { // Realiza o login do usuário, verificando o login e a senha, e retorna um token de sessão se bem-sucedido.
	e.mutex.Lock()         // Trava o acesso ao estado para evitar condições de corrida
	defer e.mutex.Unlock() // Libera a trava ao final da função, mesmo que haja um retorno antecipado

	loginNormalizado := strings.ToLower(strings.TrimSpace(login))
	u, existe := e.usuarios[loginNormalizado]
	if !existe || !senhaConfere(u.SenhaHash, senha) {
		registrar("LOGIN usuario=%s resultado=falha", loginNormalizado)
		return comum.LoginResposta{}, errors.New("usuário ou senha incorretos")
	}
	if !strings.HasPrefix(u.SenhaHash, "$2") {
		hash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
		if err == nil {
			u.SenhaHash = string(hash)
			e.usuarios[loginNormalizado] = u
			_ = e.salvarUsuariosSemLock()
		}
	}

	token, err := novoToken()
	if err != nil {
		registrar("LOGIN usuario=%s resultado=falha_sessao", loginNormalizado)
		return comum.LoginResposta{}, errors.New("não foi possível criar a sessão")
	}
	e.sessoes[token] = u.Login
	registrar("LOGIN usuario=%s perfil=%s resultado=sucesso", u.Login, u.Perfil)
	nonce := uint64(0)
	if e.ledger != nil && u.CarteiraID != "" {
		nonce = e.ledger.store.Nonce(u.CarteiraID)
	}
	return comum.LoginResposta{Token: token, Nome: u.Nome, Perfil: u.Perfil, Usuario: u.Login, CarteiraID: u.CarteiraID, ChavePublica: u.ChavePublica, NonceLedger: nonce}, nil
}

func senhaConfere(hash, senha string) bool {
	if strings.HasPrefix(hash, "$2") {
		return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
	}
	legado := sha256.Sum256([]byte(senha))
	return hash == hex.EncodeToString(legado[:])
}

// Esta função só deve ser chamada quando o mutex do estado já estiver travado.
func (e *Estado) usuarioDaSessaoSemLock(token string) (usuario, error) { // Retorna o usuário associado a um token de sessão, assumindo que o mutex do estado já está travado.
	login, existe := e.sessoes[token]
	if !existe || token == "" {
		return usuario{}, errors.New("faça login antes de continuar")
	}
	return e.usuarios[login], nil
}

// novoToken gera uma chave aleatória para a sessão, sem colocar a senha nela.
func novoToken() (string, error) { // Gera um token aleatório de 24 bytes codificado em hexadecimal para identificar a sessão do usuário.
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
