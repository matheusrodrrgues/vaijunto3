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

Ao terminar, `docker compose down` encerra os serviços. Dados, logs e chaves permanecem nos diretórios montados. O [roteiro da apresentação](docs/ROTEIRO_APRESENTACAO.md) detalha a divisão da demonstração entre os dois integrantes.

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

Escolha o teste que corresponde ao critério que quer demonstrar.

| O que provar | Comando | O que o teste verifica |
| --- | --- | --- |
| Gasto duplo e assinatura | `go test ./ledger -run '^TestAssinaturaNonceEGastoDuploSaoRejeitados$' -count=1 -v` | Conflito durante a preparação, nonce repetido, assinatura forjada e saldo insuficiente com nonce válido. |
| Pagamento do itinerário | `go test ./ledger -run '^TestRepasseAguardaConclusaoDasTresCaronas$' -count=1 -v` | As duas primeiras conclusões mantêm o bloqueio. A última repassa R$ 25,00, R$ 35,00 e R$ 45,00 aos três motoristas. |
| Identidade, embarque e auditoria | `go test ./servidor -run '^TestFluxoCompletoReservaEscrowPagamentoEAvaliacao$' -count=1 -v` | Bloqueio ou avaliação com chave alheia e código inválido ou repetido são recusados. O histórico encontra a conclusão, o repasse e a avaliação legítima. |
| Adulteração local | `go test ./ledger -run '^TestLedgerAdulteradoNaoAbre$' -count=1 -v` | A abertura rejeita o arquivo de teste adulterado. |
| Quórum, histórico remoto e retorno | `go test ./servidor -run '^TestLedgerDistribuidoMantemQuorumComUmNoForaERecuperaReplica$' -count=1 -v` | Uma queda mantém a maioria, duas derrubam o quórum, histórico inválido é rejeitado e a réplica recuperada responde à auditoria sem as outras. |
| Recuperação da reserva | `go test ./servidor -run 'Test(CoordenadorRetoma|RespostaDeCommitPerdida|RecuperacaoEstorna)' -count=1 -v` | Retomada após reinício, consulta de commit perdido e estorno quando a reserva aborta. |

### Simulação com três empresas

No laboratório Linux, suba uma empresa Docker por computador e use uma **data livre**. Rode o comando abaixo de uma máquina com Go.

```bash
bash scripts/simular-laboratorio.sh "$(date -d '+1 day' +%F)" 172.16.201.10 172.16.201.8 172.16.201.6
```

Os IPs acima foram os do ensaio anterior, na ordem A, B e C. Confirme os IPs antes de repetir. O script publica **uma vaga por trecho**, simula **12 passageiros** com até **6 operações simultâneas** e exige **uma única reserva final**, sem pendências. O relatório JSON registra os três digests e o saldo bloqueado da reserva vencedora. O CSV resume a carga e as latências.

No Windows, com Docker ativo e dados de teste isolados, use os scripts de validação e de simulação. O segundo também executa uma rodada com parada e retorno da empresa B no Compose.

```powershell
.\scripts\validar-entrega.ps1
.\scripts\testar-docker-completo.ps1 -Data (Get-Date).AddDays(1).ToString('yyyy-MM-dd')
```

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

Para a arguição, execute um contêiner por computador, na mesma rede local. Configure cada empresa com os IPs REST reais das outras duas. O [roteiro do laboratório](docs/roteiro_inicializacao.md) mostra a topologia, os comandos e as verificações. Use a mesma versão do projeto e dados compatíveis nos três nós.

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
