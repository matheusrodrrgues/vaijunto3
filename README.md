# VaiJunto 3

**Consórcio distribuído de caronas com carteira de tokens, pagamento em garantia e reputação auditável.**

Projeto do Problema 3 de TEC502. Um passageiro reserva um itinerário com caronas de empresas diferentes em uma única operação. Cada empresa mantém seus usuários, caronas e assentos. As três empresas replicam o ledger de identidades, créditos, embarques, repasses e reputação.

[Executar](#execução-rápida-com-docker) · [Demonstrar](#demonstração-do-fluxo-completo) · [Arquitetura](#arquitetura) · [Auditar](#auditoria-independente) · [Testes](#testes-e-validação) · [Barema](#evidências-do-barema) · [Laboratório](#execução-em-três-computadores)

## Execução rápida com Docker

Use o Docker Engine com Compose v2. Execute os comandos na raiz do repositório. O exemplo usa PowerShell e o cenário de uma empresa por contêiner na mesma máquina.

```powershell
docker compose --profile demonstracao build empresa-a empresa-b empresa-c cliente motorista preparador
docker compose up -d empresa-a empresa-b empresa-c
docker compose ps
Invoke-RestMethod 'http://localhost:8081/api/v1/consortium/health'
```

| Serviço | Empresa | Porta TCP no host | Porta REST no host |
| --- | --- | ---: | ---: |
| `empresa-a` | CaronasGo | 9001 | 8081 |
| `empresa-b` | LulaTransportes | 9002 | 8082 |
| `empresa-c` | TetraCaronas | 9003 | 8083 |

Prepare o cenário quando os três serviços estiverem disponíveis. Use a mesma data na busca e na simulação.

```powershell
$DataViagem = '2026-12-08'
docker compose --profile demonstracao run --rm --no-deps preparador -data $DataViagem
docker compose run --rm --no-deps cliente
```

O preparador publica **Salvador → Feira de Santana → Vitória da Conquista → Montes Claros**, com uma carona por empresa, uma vaga por trecho e preço total de **R$ 105,00 em créditos simulados**. Para um cenário novo, use dados novos e isolados para as três empresas. Separe os volumes da demonstração dos seus dados anteriores.

## Demonstração do fluxo completo

Abra os três terminais de motorista. O preparador cria os usuários de demonstração `motorista-empresa-a`, `motorista-empresa-b` e `motorista-empresa-c`. A senha padrão dessas contas de laboratório é `1234`.

```powershell
docker compose run --rm --no-deps motorista
docker compose run --rm --no-deps -e VAIJUNTO_SERVER=empresa-b:9000 motorista
docker compose run --rm --no-deps -e VAIJUNTO_SERVER=empresa-c:9000 motorista
```

1. No terminal do passageiro, crie uma conta e entre. A carteira começa zerada. Use **6 – Recarregar conta** para simular R$ 150,00 com o cartão fictício `**** 4242`. A empresa emite os créditos após a confirmação. A referência da recarga impede crédito em duplicidade.
2. Use **2 – Buscar corrida e reservar** para confirmar o itinerário de Salvador a Montes Claros na data preparada. Na carteira, confira **R$ 45,00 disponíveis** e **R$ 105,00 bloqueados**.
3. Abra **3 – Minhas reservas** e forneça a cada motorista o código da respectiva carona. Reservas novas usam oito caracteres em dois grupos, como `ABCD-2345`. No terminal do motorista, use **5 – Iniciar corrida e marcar passageiros presentes** e digite o código recebido.
4. Após cada chegada, use **9 – Concluir corrida** no terminal do motorista da carona. Confira que o saldo fica bloqueado até a última conclusão. A rede registra o repasse pela empresa do passageiro e credita os três motoristas juntos.
5. No terminal do passageiro, use **7 – Avaliar motorista** e consulte a reputação pública pela carteira. Para uma denúncia vinculada à reserva, use **9 – Registrar denúncia sobre uma reserva**.

Consulte o demonstrativo mensal e a auditoria. O mês dos repasses é UTC e depende da data em que a operação foi registrada.

```powershell
$MesAcerto = [DateTime]::UtcNow.ToString('yyyy-MM')
Invoke-RestMethod "http://localhost:8081/api/v1/ledger/settlements?month=$MesAcerto"
8081..8083 | ForEach-Object {
    Invoke-RestMethod "http://localhost:$_/api/v1/ledger/audit" |
        Select-Object empresa_id, registros, auditoria
}
```

No demonstrativo, saldo negativo indica valor a pagar e positivo indica valor a receber. O ledger calcula o demonstrativo. O acerto mensal entre as empresas é operacional.

Ao terminar, `docker compose down` encerra os serviços. Dados, logs e chaves permanecem nos diretórios montados. O [roteiro de validação](docs/VALIDACAO_BAREMA.md) reúne as verificações para a apresentação.

## Arquitetura

```mermaid
flowchart LR
    P["Passageiro"] -->|"TCP + JSON"| A["A · CaronasGo"]
    MB["Motorista B"] -->|"TCP + JSON"| B["B · LulaTransportes"]
    MC["Motorista C"] -->|"TCP + JSON"| C["C · TetraCaronas"]

    A <-->|"REST + JSON"| B
    A <-->|"REST + JSON"| C
    B <-->|"REST + JSON"| C

    A --> DA[("Dados locais A + ledger A")]
    B --> DB[("Dados locais B + ledger B")]
    C --> DC[("Dados locais C + ledger C")]
```

O VaiJunto 3 estende a arquitetura do V2 com um **ledger distribuído implementado em Go**. Os terminais usam TCP com sua própria empresa. Os servidores se comunicam por REST para consultar trechos, coordenar reservas e replicar registros. A empresa do passageiro coordena aquela reserva. Qualquer empresa pode propor operações do ledger. Cada nó mantém seus próprios arquivos.

### Sequência da reserva distribuída

O exemplo mostra a empresa A coordenando vagas nas empresas responsáveis pelos trechos. A preparação de **assentos** e a certificação de **créditos** são etapas distintas. Para confirmar o itinerário, são necessários todos os assentos e um escrow certificado.

```mermaid
sequenceDiagram
    autonumber
    actor P as Passageiro
    participant A as Empresa do passageiro
    participant E as Empresas dos trechos
    participant L as Réplicas do ledger

    P->>A: Confirmar itinerário com ordem de escrow assinada
    A->>E: Preparar assentos de todos os trechos
    alt Algum trecho indisponível
        E-->>A: Preparação recusada
        A->>E: Abortar preparações feitas
        A-->>P: Reserva recusada
    else Todos os trechos preparados
        E-->>A: Assentos bloqueados
        A->>A: Persistir coordenação aguardando escrow
        A->>L: Propor bloqueio dos créditos
        alt Escrow recusado
            L-->>A: Falha de validação ou de quórum
            A-->>P: Reserva sem confirmação
            A->>E: Recuperação libera os assentos
        else Escrow certificado
            L-->>A: Votos da maioria e créditos bloqueados
            A->>A: Persistir decisão de commit
            A->>E: Confirmar os assentos de forma idempotente
            alt Participantes confirmam
                E-->>A: Trechos confirmados
                A-->>P: Reserva confirmada
            else Falha durante a confirmação
                Note over A,E: A recuperação retoma o commit ou aborta a reserva
                Note over A,L: Se um participante abortou, o saldo é estornado
            end
        end
    end
```

### Sequência de embarque, conclusão e repasse

O código é associado à reserva e à carona. O terminal do passageiro consegue recuperá-lo com sua chave local. O ledger compara o código apresentado no embarque com o hash guardado no escrow.

```mermaid
sequenceDiagram
    autonumber
    actor P as Passageiro
    actor M as Motorista da carona
    participant A as Empresa do passageiro
    participant E as Empresa do motorista
    participant L as Réplicas do ledger

    loop Para cada carona do itinerário
        P->>M: Informar código de embarque
        M->>E: Iniciar corrida e assinar a lista de presença
        E->>L: Registrar embarque e ausências
        L-->>E: Presença validada com o código da reserva
        M->>E: Concluir corrida ao chegar
        E->>L: Enviar conclusão assinada
        alt Ainda falta concluir uma carona
            L-->>E: Escrow permanece bloqueado
        else Todas as caronas concluídas com presença
            L->>L: Aplicar repasses a todos os motoristas no mesmo registro
            L-->>E: Itinerário liquidado
        end
    end
    P->>A: Enviar avaliação assinada
    A->>L: Registrar avaliação
```

### Sequência de quórum e recuperação

Na rede de três empresas, o certificado exige **dois votos Ed25519 sobre o mesmo hash**. O hash vincula o comando e os registros anteriores dos recursos afetados. Uma réplica que retorna verifica o certificado e o encadeamento antes de aplicar os registros faltantes.

```mermaid
sequenceDiagram
    autonumber
    participant A as Empresa A
    participant B as Empresa B
    participant C as Empresa C

    A->>A: Validar e preparar a proposta local
    A->>B: POST /ledger/prepare com o comando
    B-->>A: Voto assinado sobre o hash da proposta
    Note over C: Réplica temporariamente indisponível
    A->>A: Gravar decisão com dois votos sobre o mesmo hash
    A->>B: POST /ledger/commit com o registro certificado
    Note over C: Réplica volta à rede
    C->>A: GET /ledger/records
    A-->>C: Histórico com certificados
    C->>C: Verificar votos, assinatura e hashes antes de importar
```

A maioria mantém as operações do ledger quando um nó está fora e os outros dois concordam. Uma reserva que depende dos assentos do nó indisponível segue as regras de disponibilidade de seus trechos.

## Regras de negócio

| Evento | Efeito |
| --- | --- |
| Cadastro | Chave Ed25519 gerada pelo cliente. A rede registra a chave pública e a carteira começa com saldo zero. |
| Recarga | Cartão fictício e créditos emitidos pela empresa. O intervalo aceito é de R$ 1,00 a R$ 10.000,00 por recarga. |
| Reserva confirmada | Créditos passam do saldo disponível para o bloqueado. Cada trecho tem seu valor e sua carteira beneficiária. |
| Conclusão do itinerário | Liquidação conjunta após presença e conclusão de todas as caronas. |
| Cancelamento do passageiro | Com 24 horas ou mais de antecedência da primeira saída, devolução integral. Com menos de 24 horas, retenção de 20% por trecho e registro de cancelamento tardio. |
| Cancelamento pelo motorista | Devolução integral para a reserva elegível e invalidação dos assentos do itinerário. |
| Ausência registrada | Devolução integral do escrow e ocorrência vinculada ao passageiro. Esta é a regra do protótipo para ausência. |
| Avaliação ou denúncia | A avaliação exige viagem concluída. O passageiro pode denunciar um motorista associado à própria reserva. |

Cada réplica calcula o estorno e a retenção a partir da primeira saída registrada e do horário do comando assinado. As retenções são calculadas na menor unidade do saldo, com arredondamento para baixo por trecho.

## API para demonstração e auditoria

Por padrão, use `http://localhost:8081` para a empresa A no Compose. Os caminhos abaixo têm o prefixo `/api/v1` nas chamadas reais.

| Método e caminho | Uso |
| --- | --- |
| `GET /consortium/health` | Disponibilidade das empresas e dos pares |
| `GET /rides/search` | Catálogo local de trechos |
| `POST /reservations/prepare`, `/commit`, `/abort` | Preparar, confirmar e compensar assentos |
| `POST /ledger/prepare`, `/commit`, `/abort` | Preparar e votar, aplicar certificado e liberar preparação |
| `GET /ledger/key` | Chave pública do nó |
| `GET /ledger/records` | Histórico de registros assinados |
| `GET /ledger/audit` | Resultado da auditoria, saldos, escrows e viagens |
| `GET /ledger/balance?wallet=<id>` | Saldo disponível e bloqueado da carteira |
| `GET /ledger/reputation?user=<id>` | Eventos da carteira consultada |
| `GET /ledger/settlements?month=AAAA-MM` | Repasses e saldo a compensar por empresa |

Os contratos de requisição, respostas e idempotência estão na [referência da API REST](docs/API_REST.md).

## Auditoria independente

`/ledger/audit` mostra a revisão que cada servidor fez do seu próprio histórico. Para uma segunda verificação, execute o auditor em qualquer máquina com acesso REST. Ele lê os registros, verifica assinaturas, quórum e encadeamento, reexecuta as operações em memória e compara o conjunto de IDs e hashes das réplicas consultadas.

O exemplo abaixo usa Bash e os endereços do Compose local.

```bash
REST='empresa-a=http://127.0.0.1:8081,empresa-b=http://127.0.0.1:8082,empresa-c=http://127.0.0.1:8083'
mkdir -p relatorios
go run ./cmd/auditar -rest "$REST" -salvar-chaves relatorios/chaves-consorcio.json
```

O resultado deve mostrar `"auditoria": "válida"`, quórum `2` e o mesmo `digest` nas três réplicas. Use `-itinerario <ID>` para ver bloqueio, embarques, conclusão, repasses e reputação. Use `-carteira <ID>` para ver recargas, movimentações, saldo reconstruído e reputação da identidade.

Com as chaves públicas registradas, é possível consultar só uma réplica mesmo com as demais desligadas. O quórum histórico continua sendo calculado pelas **três chaves** do arquivo. Confira a origem das chaves na rede do laboratório antes de guardar o arquivo.

```bash
read -rp 'ID do itinerário: ' ITINERARIO
go run ./cmd/auditar -rest 'empresa-c=http://127.0.0.1:8083' \
  -chaves relatorios/chaves-consorcio.json -itinerario "$ITINERARIO"
```

Uma única réplica permite verificar o histórico que ela entregou até aquele momento. Compare as três após a sincronização para verificar se têm o mesmo conjunto de registros. Há comandos para Linux, consulta de carteira e coleta de evidências no [roteiro de validação do barema](docs/VALIDACAO_BAREMA.md).

## Testes e validação

Rode os comandos abaixo na raiz do projeto com Go compatível com o [go.mod](go.mod).

```bash
go test ./... -count=1
go vet ./...
```

### Como ler a saída

Rode o comando do teste escolhido na raiz do projeto. Com `-v`, o Go mostra o nome do teste e a linha `--- PASS`. Confira se ela cita o teste esperado. Um filtro digitado errado pode terminar com `[no tests to run]`, sem executar a verificação. `-count=1` força uma nova execução.

Nos testes de rejeição, como adulteração e gasto duplo, **`PASS` significa que o sistema recusou a operação simulada**. Você pode rodar os testes Go com os servidores desligados. Eles criam servidores de teste e arquivos temporários conforme necessário.

### Testes automatizados por área

Os 55 testes estão listados abaixo. Comece pelos grupos de ledger e de quórum para os cenários centrais do barema.

<details open>
<summary>Ledger, pagamento e identidade</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./ledger -run '^TestAssinaturaNonceEGastoDuploSaoRejeitados$' -count=1 -v` | O segundo preparo conflita com o primeiro. Após a confirmação, o nonce repetido e uma nova tentativa sem saldo suficiente são recusados. A assinatura forjada também é rejeitada. |
| `go test ./ledger -run '^TestRepasseAguardaConclusaoDasTresCaronas$' -count=1 -v` | As duas primeiras conclusões mantêm R$ 105,00 reservados. A última libera R$ 25,00, R$ 35,00 e R$ 45,00 aos motoristas e deixa R$ 45,00 disponíveis ao passageiro. |
| `go test ./ledger -run '^TestLedgerAdulteradoNaoAbre$' -count=1 -v` | A abertura do arquivo com histórico alterado retorna erro. |
| `go test ./ledger -run '^TestEscrowLiquidaTodosOsTrechosAtomicamente$' -count=1 -v` | A liquidação credita os beneficiários, zera o bloqueio e mantém o histórico auditável. |
| `go test ./ledger -run '^TestEscrowCancelaComDevolucaoERetencaoDeterministicas$' -count=1 -v` | De R$ 40,00 bloqueados, R$ 32,00 voltam ao passageiro e R$ 8,00 são creditados ao motorista. |
| `go test ./ledger -run '^TestReputacaoExigeParticipacaoNoItinerario$' -count=1 -v` | A avaliação vinculada ao itinerário registra a nota 5 na carteira do motorista participante. |
| `go test ./ledger -run '^TestRedeCalculaCancelamentoERegistraOcorrencias$' -count=1 -v` | O cancelamento tardio retém 20%, a ausência devolve o valor da reserva e o ledger registra as duas ocorrências e a denúncia. |
| `go test ./ledger -run '^TestMotoristaRegistraEmbarqueAntesDoPagamento$' -count=1 -v` | O passageiro não consegue iniciar a carona como motorista. O embarque confirmado ainda não libera o repasse e impede cancelar aquele escrow. |
| `go test ./ledger -run '^TestCodigoEmbarquePreservaFormatoDasReservasAntigas$' -count=1 -v` | A reserva antiga conserva o código original. A nova gera oito caracteres e recupera o mesmo código em consultas repetidas. |

</details>

<details>
<summary>Fluxo completo, quórum e recuperação</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./servidor -run '^TestFluxoCompletoReservaEscrowPagamentoEAvaliacao$' -count=1 -v` | A recarga repetida não duplica créditos. Chaves alheias e códigos inválidos ou repetidos são recusados. O auditor encontra o embarque, a conclusão, o repasse e a avaliação. |
| `go test ./servidor -run '^TestLedgerDistribuidoMantemQuorumComUmNoForaERecuperaReplica$' -count=1 -v` | Dois nós certificam, um só não altera saldo, o auditor rejeita histórico adulterado ou com um voto e consegue consultar C sozinha após a sincronização. |
| `go test ./servidor -run '^TestRecuperacaoEstornaEscrowQuandoParticipanteAborta$' -count=1 -v` | O coordenador fecha a reserva como abortada e restitui os créditos bloqueados. |
| `go test ./servidor -run '^TestCoordenadorRetomaCommitDepoisDeReiniciar$' -count=1 -v` | Após cair entre confirmações, o coordenador retoma a decisão persistida e confirma os trechos restantes. |
| `go test ./servidor -run '^TestRespostaDeCommitPerdidaERecuperadaPorConsultaDeEstado$' -count=1 -v` | Mesmo sem receber a resposta do commit, o coordenador consulta o estado remoto e conclui a reserva. |
| `go test ./servidor -run '^TestRecuperacaoCompensaCommitQuandoPreparacaoRemotaExpirou$' -count=1 -v` | A expiração de um preparo remoto desfaz a confirmação já enviada e devolve todos os assentos. |
| `go test ./servidor -run '^TestRecuperacaoContinuaTentandoAteParticipanteVoltar$' -count=1 -v` | A decisão continua pendente durante a queda. A operação local segue e o participante confirma ao voltar. |

</details>

<details>
<summary>Vagas, concorrência e cancelamentos</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./servidor -run '^TestVariosClientesDisputamMesmoAssento$' -count=1 -v` | Entre 30 clientes concorrentes, só um confirma a última vaga. |
| `go test ./servidor -run '^TestCargaDistribuidaNaoVendeUltimoAssentoDuasVezes$' -count=1 -v` | A carga distribuída mantém uma única confirmação para o último assento. |
| `go test ./servidor -run '^TestPassageirosDeEmpresasDiferentesDisputamUltimoAssentoSimultaneamente$' -count=1 -v` | Passageiros de empresas diferentes disputam a mesma vaga e o consórcio registra exatamente um vencedor. |
| `go test ./servidor -run '^TestFalhaNaPreparacaoRemotaDesfazTrechoLocal$' -count=1 -v` | Se o trecho remoto perdeu a vaga desde a busca, o preparo local é desfeito. |
| `go test ./servidor -run '^TestQuedaDoServidorRemotoNaoDeixaAssentoLocalBloqueado$' -count=1 -v` | A reserva falha com o servidor remoto fora e a vaga local volta a ficar disponível. |
| `go test ./servidor -run '^TestPreparacaoAbandonadaExpiraELiberaAssento$' -count=1 -v` | O preparo expira, libera o assento e fica com estado abortado. |
| `go test ./servidor -run '^TestPreparacaoRepetidaEIdempotente$' -count=1 -v` | Repetir a preparação ou a confirmação com o mesmo ID preserva uma única alteração na vaga. |
| `go test ./servidor -run '^TestPreparacaoSobreviveAReinicioDoParticipante$' -count=1 -v` | O preparo reaparece após o reinício com a vaga ainda bloqueada. Abortar libera o assento. |
| `go test ./servidor -run '^TestReservaEDevolucaoDeAssentos$' -count=1 -v` | Reservar desconta assentos de todos os trechos do itinerário local. Cancelar devolve a mesma quantidade. |
| `go test ./servidor -run '^TestItinerarioNaoEConfirmadoPelaMetade$' -count=1 -v` | Com o segundo trecho lotado, a confirmação falha e o primeiro mantém as vagas anteriores. |
| `go test ./servidor -run '^TestCancelarCaronaCancelaAReservaCompleta$' -count=1 -v` | Cancelar uma carona invalida a reserva que a usa e devolve as vagas dos demais trechos. |
| `go test ./servidor -run '^TestCancelamentoDistribuidoPendenteSobreviveAoReinicio$' -count=1 -v` | A invalidação pendente é recuperada do arquivo após o reinício. |
| `go test ./servidor -run '^TestMotoristaCancelaCaronaEInvalidaReservaDistribuida$' -count=1 -v` | O coordenador cancela a reserva, todas as empresas abortam a transação e liberam as vagas. |
| `go test ./servidor -run '^TestCancelamentoDaCaronaRetomaQuandoCoordenadorVolta$' -count=1 -v` | A invalidação fica pendente enquanto o coordenador está fora. Quando ele volta, a reserva é cancelada e a vaga remota é liberada. |

</details>

<details>
<summary>Busca e API REST</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./servidor -run '^TestBuscaSemDataMostraCorridasDisponiveis$' -count=1 -v` | A busca sem data retorna as duas opções disponíveis, com datas e vagas corretas. |
| `go test ./servidor -run '^TestBuscaDistribuidaCombinaTresEmpresas$' -count=1 -v` | A busca encontra um itinerário que combina os trechos das três empresas. |
| `go test ./servidor -run '^TestBuscaDistribuidaContinuaParcialComServidorFora$' -count=1 -v` | A busca continua com os trechos disponíveis e indica que o resultado é parcial. |
| `go test ./servidor -run '^TestAPIRestBuscaSomenteTrechosLocaisDisponiveis$' -count=1 -v` | O catálogo REST devolve trechos da própria empresa que ainda têm vaga. |
| `go test ./servidor -run '^TestAPITransacionalExigeChaveDeIdempotenciaCorrespondente$' -count=1 -v` | A API rejeita chave ausente ou divergente. Repetir a chave correta mantém só um desconto na vaga. |
| `go test ./servidor -run '^TestAPIRestInformaSaudeEPropagaRequestID$' -count=1 -v` | A API responde HTTP 200 com saúde da empresa em JSON e devolve o ID da requisição. |
| `go test ./servidor -run '^TestAPIRestRecusaMetodoERecursoDesconhecido$' -count=1 -v` | Método incorreto recebe HTTP 405 com o cabeçalho Allow. Rota desconhecida recebe HTTP 404. |
| `go test ./servidor -run '^TestConsultaConsorcioContinuaComEmpresaIndisponivel$' -count=1 -v` | A consulta responde com sucesso e distingue o par disponível do indisponível. |
| `go test ./servidor -run '^TestConsultaConsorcioRespeitaTimeout$' -count=1 -v` | Um par lento é marcado como indisponível dentro do limite de espera. |
| `go test ./servidor -run '^TestAPIRestExpoeDiagnosticoAgregadoSemDadosDeUsuarios$' -count=1 -v` | O diagnóstico devolve contagens de transações e coordenações, sem incluir dados de usuários. |

</details>

<details>
<summary>Configuração, persistência e logs</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./servidor -run '^TestConfiguracaoSeparaDiretoriosPorEmpresa$' -count=1 -v` | A identidade e os caminhos dos usuários, do estado e do log são definidos por empresa. |
| `go test ./servidor -run '^TestConfiguracaoAceitaCaminhosExplicitos$' -count=1 -v` | Um diretório de dados informado na configuração é respeitado. |
| `go test ./servidor -run '^TestConfiguracaoRecusaIDInseguro$' -count=1 -v` | A configuração rejeita um ID que contém travessia de diretório. |
| `go test ./servidor -run '^TestConfiguracaoCarregaParesOrdenados$' -count=1 -v` | Os pares ficam em ordem por ID, a barra final da URL é normalizada e o timeout configurado é aplicado. |
| `go test ./servidor -run '^TestConfiguracaoRecusaParLocalEURLInvalida$' -count=1 -v` | A configuração rejeita o próprio nó como par, IDs repetidos e URLs inválidas. |
| `go test ./servidor -run '^TestCaronasEReservasContinuamDepoisDeReiniciar$' -count=1 -v` | O servidor restaura caronas e reservas, preservando a quantidade de vagas. |
| `go test ./servidor -run '^TestEmpresasMantemUsuariosCaronasEReservasIsolados$' -count=1 -v` | Cada empresa lê e grava apenas seus usuários, caronas e reservas nos respectivos arquivos. |
| `go test ./servidor -run '^TestCadastroSalvoEmJSON$' -count=1 -v` | O cadastro é restaurado do JSON, a conta duplicada é rejeitada e a senha não aparece em texto claro. |
| `go test ./servidor -run '^TestLogNaoGravaSenhaNemToken$' -count=1 -v` | As tentativas de login ficam registradas sem incluir senha ou token. |

</details>

<details>
<summary>Preparação do cenário</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./preparador -run '^TestInterpretarEmpresas$' -count=1 -v` | O mapa associa cada ID ao endereço TCP correto. |
| `go test ./preparador -run '^TestInterpretarEmpresasExigeTresInstancias$' -count=1 -v` | A configuração é recusada se faltar uma das três empresas. |
| `go test ./preparador -run '^TestCaronaIgualReutilizaSomenteTrechoDisponivel$' -count=1 -v` | O preparador reutiliza uma carona igual que ainda tem assento e descarta a opção lotada. |

</details>

<details>
<summary>Métricas e relatórios do simulador</summary>

| Comando individual | Resultado esperado |
| --- | --- |
| `go test ./simulador -run '^TestConfiguracaoRelacionaTCPESTPorEmpresa$' -count=1 -v` | Cada empresa recebe os endereços TCP e REST corretos. |
| `go test ./simulador -run '^TestRelatorioCalculaLatenciaEVazao$' -count=1 -v` | O relatório calcula contagens, latências e vazão a partir das operações simuladas. |
| `go test ./simulador -run '^TestRelatoriosJSONECSVSaemNoDisco$' -count=1 -v` | Os dois formatos são gravados em um diretório temporário. |

</details>

### Simulação com três empresas

No laboratório Linux, suba uma empresa Docker por computador e use uma **data livre**. Rode o comando abaixo de uma máquina com Go.

```bash
bash scripts/simular-laboratorio.sh "$(date -d '+1 day' +%F)" 172.16.201.10 172.16.201.8 172.16.201.6
```

Os IPs acima foram os do ensaio anterior, na ordem A, B e C. Confirme os IPs antes de repetir. O script publica **uma vaga por trecho** e simula **12 passageiros** com até **6 operações simultâneas**. O resultado esperado é **1 reserva final**, **0 inconsistências** e **`APROVADO: true`**. No JSON, confira **10.500 centavos bloqueados** e os três digests iguais. O CSV resume a carga e as latências.

No Windows, com Docker ativo e dados de teste isolados, use os scripts de validação e de simulação. O segundo também executa uma rodada com parada e retorno da empresa B no Compose.

```powershell
.\scripts\validar-entrega.ps1
.\scripts\testar-docker-completo.ps1 -Data (Get-Date).AddDays(1).ToString('yyyy-MM-dd')
```

| Rodada | Resultado esperado |
| --- | --- |
| Validação local | O script conclui a formatação, a análise estática, os testes, a compilação e a conferência do Compose sem erros. Use `-SemDocker` para rodar apenas as etapas Go. |
| Concorrência no Compose | `relatorios/concorrencia.json` e `relatorios/concorrencia.csv` mostram uma reserva final, nenhuma inconsistência e os três digests iguais no JSON. |
| Queda e retorno no Compose | `relatorios/falha-recuperacao.json` e `relatorios/falha-recuperacao.csv` registram o resultado da carga. O JSON registra a parada e o retorno da B e a auditoria final. As três empresas devem terminar sem preparações nem coordenações pendentes. |

### Evidências do barema

| Item | Evidência para apresentar |
| --- | --- |
| 1. Arquitetura e plataforma | Topologia de três empresas, comunicação TCP/REST e ledger próprio permissionado em Go. |
| 2. Consenso e disponibilidade | Recarga com C parada, recusa com só A disponível e digests iguais após o retorno. |
| 3. Imutabilidade e adulteração | Teste automatizado e início de um contêiner com uma cópia alterada do histórico. |
| 4. Moeda e gasto duplo | Emissão simulada, saldo disponível/bloqueado e teste de segunda tentativa sobre os mesmos créditos. |
| 5. Pagamento | Reserva de R$ 105,00, saldo bloqueado até a última conclusão e repasses de R$ 25,00, R$ 35,00 e R$ 45,00. |
| 6. Cancelamento | Estorno integral dentro do prazo e devolução de R$ 84,00 com retenção de R$ 21,00 para um cancelamento tardio de R$ 105,00. |
| 7. Reputação | Histórico de avaliação, denúncia, ausência ou cancelamento tardio na carteira. O histórico segue consultável pelo ID original em outra empresa. A migração automática para uma nova carteira é uma limitação. |
| 8. Identidade | Cadastro com chave pública no ledger e chave privada local. Teste que rejeita assinatura forjada. |
| 9. Auditoria | Relatórios de itinerário e de carteira reconstruídos por outra réplica usando as chaves previamente coletadas. |
| 10. Testes | Saída `PASS` dos comandos acima e relatórios JSON/CSV de simulação. |
| 11. Emulação | Um `hostname` e um `docker ps` por computador, teste de parada/retorno e rejeição da cópia adulterada. |

Os passos ao vivo e os resultados a salvar estão no [roteiro do barema](docs/VALIDACAO_BAREMA.md). Os parâmetros e as métricas estão no [guia do simulador](docs/SIMULADOR.md).

## Execução em três computadores

Use a mesma versão do projeto nos três computadores Linux e rode um contêiner por computador. Confirme o IPv4 da interface conectada à rede com `hostname -I`. O servidor usa a porta **9000** para TCP e **8080** para REST.

Construa a imagem na raiz do projeto em cada computador.

```bash
docker build -f Dockerfile.servidor -t vaijunto-servidor .
```

Informe os IPs na ordem **A, B, C** em todos os hosts. Os comandos abaixo usam os endereços do ensaio anterior. Execute apenas a linha correspondente à máquina.

```bash
# Máquina A
bash scripts/iniciar-empresa.sh empresa-a 172.16.201.10 172.16.201.8 172.16.201.6
# Máquina B
bash scripts/iniciar-empresa.sh empresa-b 172.16.201.10 172.16.201.8 172.16.201.6
# Máquina C
bash scripts/iniciar-empresa.sh empresa-c 172.16.201.10 172.16.201.8 172.16.201.6
```

O script reaproveita um contêiner existente com o mesmo nome. Se a imagem ou os IPs mudaram, pare e renomeie o contêiner antigo antes de executar o script novamente. Com as três empresas ligadas, rode em cada máquina `curl -fsS http://localhost:8080/api/v1/consortium/health` e confira se os dois pares aparecem com `disponivel: true`. Continue no [roteiro de validação](docs/VALIDACAO_BAREMA.md) para simulação, auditoria, queda e adulteração.

Para o ensaio manual, abra os clientes Linux em terminais separados. Use o IP da empresa que cada cliente deve acessar. Neste exemplo, o passageiro usa A e o motorista usa B.

```bash
VAIJUNTO_SERVER=172.16.201.10:9000 go run ./cliente
VAIJUNTO_SERVER=172.16.201.8:9000 go run ./motorista
```

Para dirigir as caronas do preparador, abra os motoristas na máquina onde ele gravou as chaves em `identidades/`. Nesse caso, use `motorista-empresa-a`, `motorista-empresa-b` e `motorista-empresa-c`, cada um com o IP da sua empresa.

Para experimentar em um terminal sem Docker, rode `go run ./servidor` e, em terminais separados, `go run ./motorista` e `go run ./cliente`. Esse modo padrão sobe uma empresa em `127.0.0.1:9000`. O endereço do cliente pode ser alterado com `VAIJUNTO_SERVER`.

<details>
<summary>Variáveis de ambiente</summary>

| Variável | Padrão | Finalidade |
| --- | --- | --- |
| `VAIJUNTO_EMPRESA_ID` | `vaijunto` | Identidade da empresa |
| `VAIJUNTO_EMPRESA_NOME` | `VaiJunto` | Nome exibido |
| `VAIJUNTO_ADDR` | `:9000` | Endereço TCP |
| `VAIJUNTO_REST_ADDR` | `:8080` | Endereço REST |
| `VAIJUNTO_REST_TIMEOUT` | `2s` | Tempo limite por chamada entre nós |
| `VAIJUNTO_PARES` | vazio | Pares no formato `id=url`, separados por vírgulas |
| `VAIJUNTO_DADOS_DIR` | `dados/<id>` | Dados privados de cada empresa |
| `VAIJUNTO_LOGS_DIR` | `logs/<id>` | Logs de cada empresa |
| `VAIJUNTO_LEDGER` | `<dados>/ledger.json` | Cópia persistente do ledger |
| `VAIJUNTO_LEDGER_KEY` | `<dados>/ledger-node-key.json` | Chave privada do nó |
| `VAIJUNTO_IDENTIDADES_DIR` | `identidades` | Chaves privadas do cliente |
| `VAIJUNTO_SERVER` | `127.0.0.1:9000` | Servidor TCP escolhido pelo cliente |

</details>

## Segurança e limites

- **Autoria e integridade.** Comandos e votos usam Ed25519. Os registros são ligados por hashes SHA-256. O nonce sequencial, a validação de saldo e as travas de preparação protegem contra repetição e gasto duplo no fluxo do protótipo.
- **Chaves e dados locais.** A chave privada do cliente fica no seu terminal, em `identidades/`, montado no Compose. O nó guarda sua própria chave e réplica no diretório de dados. Preserve as chaves e mantenha-as fora do Git.
- **Modelo de confiança.** O laboratório confia nos endereços configurados dos pares para obter suas chaves públicas iniciais. A rede usa TCP e HTTP sem TLS por padrão. O protocolo é acadêmico e não oferece consenso tolerante a falhas bizantinas.
- **Histórico legado.** Arquivos anteriores continuam legíveis localmente. Registros antigos sem certificado ficam fora da sincronização, portanto deverão estar presentes em todas as réplicas que reutilizarem a base antiga.

## Organização do código

```text
cliente/      Terminal do passageiro
motorista/    Terminal do motorista
servidor/     TCP, REST, busca, reserva e recuperação distribuída
ledger/       Validação, votos, saldos, escrows, repasses e persistência
comum/        Protocolo, modelos e identidades compartilhadas
terminal/     Entrada e formatação dos menus
preparador/   Publicação das caronas da demonstração
simulador/    Carga concorrente, falhas simuladas e auditoria final
auditoria/    Verificação independente de certificados, histórico e saldos
cmd/auditar/  Comando de auditoria executado por um participante
scripts/      Execução e validação
docs/         Contratos, regras e roteiros
```

Mais detalhes em [Ledger](docs/LEDGER.md), [Segurança](docs/SEGURANCA.md) e [Docker](DOCKER.md).
