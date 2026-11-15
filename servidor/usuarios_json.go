package main

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"

	"vaijunto/comum"
)

type usuarioArquivo struct {
	Nome         string `json:"nome"`
	Usuario      string `json:"usuario"`
	SenhaHash    string `json:"senha_hash"`
	Perfil       string `json:"perfil"`
	ChavePublica string `json:"chave_publica,omitempty"`
	CarteiraID   string `json:"carteira_id,omitempty"`
}

// NovoEstadoComArquivo carrega as contas antes de abrir o servidor.
// As contas iniciais só são gravadas quando o arquivo ainda não existe.
func NovoEstadoComArquivo(caminho string) (*Estado, error) {
	return novoEstadoEmpresaComArquivo(empresaPadraoID, empresaPadraoNome, caminho)
}

func novoEstadoEmpresaComArquivo(empresaID, empresaNome, caminho string) (*Estado, error) {
	estado := NovoEstadoEmpresa(empresaID, empresaNome)
	estado.arquivoUsuarios = caminho

	conteudo, err := os.ReadFile(caminho)
	if errors.Is(err, os.ErrNotExist) {
		if err := estado.salvarUsuariosSemLock(); err != nil {
			return nil, err
		}
		return estado, nil
	}
	if err != nil {
		return nil, err
	}

	var registros []usuarioArquivo
	if err := json.Unmarshal(conteudo, &registros); err != nil {
		return nil, err
	}

	// O arquivo passa a ser a fonte das contas, sem misturar os usuários
	// carregados com as contas de demonstração criadas em NovoEstado.
	estado.usuarios = make(map[string]usuario)
	for _, registro := range registros {
		login := strings.ToLower(strings.TrimSpace(registro.Usuario))
		if login == "" || strings.TrimSpace(registro.Nome) == "" {
			return nil, errors.New("usuário inválido no arquivo de usuários")
		}
		if registro.Perfil != comum.PerfilMotorista && registro.Perfil != comum.PerfilPassageiro {
			return nil, errors.New("perfil inválido no arquivo de usuários")
		}
		if _, repetido := estado.usuarios[login]; repetido {
			return nil, errors.New("usuário repetido no arquivo de usuários")
		}
		if strings.TrimSpace(registro.SenhaHash) == "" {
			return nil, errors.New("senha_hash inválida no arquivo de usuários")
		}
		estado.usuarios[login] = usuario{
			Nome: registro.Nome, Login: login,
			SenhaHash: registro.SenhaHash, Perfil: registro.Perfil, ChavePublica: registro.ChavePublica, CarteiraID: registro.CarteiraID,
		}
	}
	return estado, nil
}

// Esta função deve ser chamada com o mutex do Estado travado, exceto durante
// a criação do servidor, quando nenhuma conexão ainda foi aceita.
func (e *Estado) salvarUsuariosSemLock() error {
	if e.arquivoUsuarios == "" {
		return nil
	}

	registros := make([]usuarioArquivo, 0, len(e.usuarios))
	for _, u := range e.usuarios {
		registros = append(registros, usuarioArquivo{
			Nome: u.Nome, Usuario: u.Login,
			SenhaHash: u.SenhaHash, Perfil: u.Perfil, ChavePublica: u.ChavePublica, CarteiraID: u.CarteiraID,
		})
	}
	sort.Slice(registros, func(i, j int) bool {
		return registros[i].Usuario < registros[j].Usuario
	})
	conteudo, err := json.MarshalIndent(registros, "", "  ")
	if err != nil {
		return err
	}
	return escreverJSONSeguro(e.arquivoUsuarios, append(conteudo, '\n'))
}
