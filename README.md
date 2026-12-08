# VaiJunto 3

**Consórcio distribuído de caronas com carteira de tokens, pagamento em garantia e reputação auditável.**

Projeto do Problema 3 de TEC502. Um passageiro reserva um itinerário com caronas de empresas diferentes em uma única operação. Cada empresa mantém seus usuários, caronas e assentos. As três empresas replicam o ledger de identidades, créditos, embarques, repasses e reputação.

[Executar](#execução-rápida-com-docker) · [Demonstrar](#demonstração-do-fluxo-completo) · [Arquitetura](#arquitetura) · [Testes](#testes-e-validação) · [Laboratório](#execução-em-três-computadores)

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

## Testes e validação

O script verifica formatação, análise estática, testes, compilação e configuração do Compose. Use PowerShell e Go compatível com o [go.mod](go.mod), cuja diretiva é `go 1.26.0`.

```powershell
.\scripts\validar-entrega.ps1
```

Use `-SemDocker` para executar as verificações Go separadamente. Com o Docker Engine ativo e dados de teste isolados, rode o cenário de concorrência e recuperação:

```powershell
.\scripts\testar-docker-completo.ps1 -Data "2026-12-08"
```

| Cenário coberto | Resultado esperado |
| --- | --- |
| Disputa pela última vaga | Exatamente uma reserva no cenário com uma vaga por trecho |
| Queda durante uma reserva | Recuperação retoma a decisão ou libera assentos e créditos |
| Uma réplica indisponível | Duas empresas podem certificar. A réplica atrasada sincroniza ao voltar |
| Voto ausente ou histórico alterado | Registro sem prova de maioria ou com hash inválido é rejeitado |
| Embarque e conclusão em múltiplas caronas | Código inválido é recusado. O repasse ocorre após a última conclusão |
| Cancelamento, ausência e reputação | Estorno e ocorrência seguem as regras do ledger |

O simulador consulta as contas que realmente tentaram reservar. Os relatórios ficam em `relatorios/`. Os parâmetros e as métricas estão no [guia do simulador](docs/SIMULADOR.md).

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
scripts/      Execução e validação
docs/         Contratos, regras e roteiros
```

Mais detalhes em [Ledger](docs/LEDGER.md), [Segurança](docs/SEGURANCA.md), [Docker](DOCKER.md) e [Integração com o VaiJunto 2](docs/INTEGRACAO_V2_COLEGA.md).
