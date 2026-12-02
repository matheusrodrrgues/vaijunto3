package comum

//Define as ações TCP, como login, publicar_carona, buscar_itinerarios e confirmar_reserva. Também define o formato de Pedido, Resposta e os dados de cada operação.
import (
	"encoding/json"
	"vaijunto/ledger"
)

// “Esse arquivo define o padrão de comunicação TCP entre cliente e servidor. O cliente envia um Pedido informando a ação e os dados;
// o servidor processa e devolve uma Resposta com o resultado ou erro. Ele centraliza operações como login, caronas, buscas e reservas.”
const (
	AcaoLogin                = "login"
	AcaoCadastro             = "cadastro"
	AcaoPublicarCarona       = "publicar_carona"
	AcaoListarCaronas        = "listar_caronas"
	AcaoListarPassageiros    = "listar_passageiros"
	AcaoCancelarCarona       = "cancelar_carona"
	AcaoBuscarItinerarios    = "buscar_itinerarios"
	AcaoConfirmarReserva     = "confirmar_reserva"
	AcaoListarReservas       = "listar_reservas"
	AcaoCancelarReserva      = "cancelar_reserva"
	AcaoConsultarCarteira    = "consultar_carteira"
	AcaoRecarregarCarteira   = "recarregar_carteira"
	AcaoListarEmbarques      = "listar_embarques"
	AcaoIniciarCorrida       = "iniciar_corrida"
	AcaoConcluirCorrida      = "concluir_corrida"
	AcaoRegistrarAvaliacao   = "registrar_avaliacao"
	AcaoConsultarReputacao   = "consultar_reputacao"
	PerfilMotorista          = "motorista"
	PerfilPassageiro         = "passageiro"
	StatusReservaConfirmada  = "confirmada"
	StatusReservaCancelada   = "cancelada pelo passageiro"
	StatusCanceladaMotorista = "cancelada pelo motorista"
	StatusReservaConcluida   = "concluida"
	StatusReservaAusencia    = "cancelada por ausência no embarque"
)

// Pedido e Resposta mantêm a mesma estrutura em todas as mensagens TCP.
// Dados fica como JSON até sabermos a ação: login pede usuário e senha,
// enquanto uma publicação precisa de rota, preços, horários e assentos.
type Pedido struct {
	ID    string          `json:"id"`
	Acao  string          `json:"acao"`
	Token string          `json:"token,omitempty"`
	Dados json.RawMessage `json:"dados,omitempty"`
}

type Resposta struct {
	ID       string          `json:"id"`
	Sucesso  bool            `json:"sucesso"`
	Mensagem string          `json:"mensagem"`
	Dados    json.RawMessage `json:"dados,omitempty"`
}

type LoginDados struct {
	Usuario string `json:"usuario"`
	Senha   string `json:"senha"`
}

type CadastroDados struct {
	Nome       string         `json:"nome"`
	Usuario    string         `json:"usuario"`
	Senha      string         `json:"senha"`
	Perfil     string         `json:"perfil"`
	Identidade ledger.Comando `json:"identidade_ledger"`
}

type LoginResposta struct {
	EmpresaID    string `json:"empresa_id"`
	Token        string `json:"token"`
	Nome         string `json:"nome"`
	Perfil       string `json:"perfil"`
	Usuario      string `json:"usuario"`
	CarteiraID   string `json:"carteira_id"`
	ChavePublica string `json:"chave_publica"`
	NonceLedger  uint64 `json:"nonce_ledger"`
}

type PublicarCaronaDados struct {
	Rota           []string `json:"rota"`
	Data           string   `json:"data"`
	Horario        string   `json:"horario"`
	Assentos       int      `json:"assentos"`
	PrecosCentavos []int    `json:"precos_centavos"`
	DuracoesMin    []int    `json:"duracoes_min"`
}

type BuscarItinerariosDados struct {
	Origem  string `json:"origem"`
	Destino string `json:"destino"`
	Data    string `json:"data"`
}

type IDDados struct {
	ID string `json:"id"`
}

type ConfirmarReservaDados struct {
	ID     string         `json:"id"`
	Escrow ledger.Comando `json:"escrow"`
}

type AvaliacaoDados struct {
	ReservaID string         `json:"reserva_id"`
	Evento    ledger.Comando `json:"evento"`
}

type IniciarCorridaDados struct {
	CaronaID string         `json:"carona_id"`
	Evento   ledger.Comando `json:"evento"`
}

type IniciarCorridaResposta struct {
	ViagemID         string `json:"viagem_id"`
	Presentes        int    `json:"presentes"`
	PagamentosFeitos int    `json:"pagamentos_feitos"`
}

type CarteiraResposta struct {
	CarteiraID string `json:"carteira_id"`
	Disponivel int64  `json:"disponivel"`
	Bloqueado  int64  `json:"bloqueado"`
}

type RecargaDados struct {
	Referencia     string `json:"referencia"`
	ValorCentavos  int64  `json:"valor_centavos"`
	MetodoSimulado string `json:"metodo_simulado"`
}

type RecargaResposta struct {
	Referencia string           `json:"referencia"`
	Status     string           `json:"status"`
	Carteira   CarteiraResposta `json:"carteira"`
}

type ReputacaoConsulta struct {
	UsuarioID string `json:"usuario_id"`
}
