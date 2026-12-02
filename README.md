# VaiJunto 3 — Consórcio distribuído com ledger

Projeto do Problema 3 de TEC502, construído sobre a arquitetura distribuída do VaiJunto 2. O V3 mantém cada empresa responsável por seus usuários, caronas, reservas e assentos e acrescenta uma blockchain permissionada (ledger replicado) para identidade, créditos, pagamentos em escrow e reputação.

## O que foi preservado e evoluído

| Base do seu VaiJunto 2 | Evolução no VaiJunto 3 |
|---|---|
| Três empresas independentes | Uma réplica do ledger em cada empresa |
| TCP + JSON entre cliente e empresa | Comandos financeiros assinados pelo cliente |
| REST + JSON entre empresas | Protocolo de consenso por quórum 2 de 3 |
| Reserva distribuída em duas fases | Escrow confirmado antes da decisão da reserva |
| Estado e recuperação próprios | Ledger durável, auditável e sincronizado |
| Idempotência e compensação | Nonce, hash encadeado e rejeição de gasto duplo |
| Simulador concorrente | Testes de consenso, fraude, adulteração e fluxo completo |

Não há servidor central nem banco compartilhado. O ledger também é distribuído: cada empresa valida os mesmos comandos e mantém sua própria réplica.

## Arquitetura

```mermaid
flowchart LR
    P[Passageiro] <-->|TCP + JSON| A[CaronasGo]
    M[Motorista] <-->|TCP + JSON| A
    A <-->|REST: reservas + ledger| B[LulaTransportes]
    A <-->|REST: reservas + ledger| C[TetraCaronas]
    B <-->|REST: reservas + ledger| C
    A --> DA[(Estado + ledger A)]
    B --> DB[(Estado + ledger B)]
    C --> DC[(Estado + ledger C)]
```

As empresas são `empresa-a` (CaronasGo), `empresa-b` (LulaTransportes) e `empresa-c` (TetraCaronas). Motorista e passageiro se conectam somente à empresa escolhida. O servidor consulta os pares, coordena reservas quando necessário e replica operações do ledger. Uma empresa pode falhar e as outras continuam atendendo; operações do ledger avançam com duas réplicas disponíveis.

## Fluxos principais

### Cadastro e identidade

1. O cliente gera localmente um par de chaves Ed25519.
2. O identificador da carteira é derivado da chave pública.
3. O cadastro envia uma declaração de identidade assinada.
4. O consórcio valida e confirma a identidade por quórum.
5. A chave privada permanece em `identidades/` no computador do usuário.

As senhas são armazenadas com bcrypt. Hashes SHA-256 da versão anterior ainda são aceitos uma vez e migrados automaticamente após login bem-sucedido.

### Reserva e pagamento

```mermaid
sequenceDiagram
    participant P as Passageiro
    participant C as Empresa coordenadora
    participant L as Ledger 2/3
    participant E as Empresas dos trechos
    P->>C: reserva + escrow assinado
    C->>E: prepare dos assentos
    E-->>C: todos preparados
    C->>L: bloquear créditos em escrow
    L-->>C: confirmado por quórum
    C->>C: persistir decisão
    C->>E: commit idempotente
    C-->>P: reserva confirmada
```

O escrow descreve um beneficiário por trecho. O código de embarque confirma a presença. Ao chegar ao destino, o motorista escolhe **Concluir corrida**. Após a última conclusão do itinerário, a rede debita o escrow, passa o valor pela empresa do passageiro e credita todos os motoristas na mesma operação. Qualquer nó fornece os repasses e o saldo a compensar por empresa em `GET /api/v1/ledger/settlements?month=AAAA-MM`.

### Cancelamento

- Cada réplica aplica a regra a partir da primeira saída registrada no escrow e do horário do comando assinado.
- Com pelo menos 24 horas de antecedência: devolução integral.
- Com menos de 24 horas: 80% retorna ao passageiro e 20% é distribuído aos motoristas dos trechos.
- Cancelamento pelo motorista: devolução integral e invalidação distribuída da reserva.

### Reputação

A avaliação é um comando assinado. Só é aceita após uma reserva concluída e quando autor e avaliado participaram do itinerário registrado. Os eventos ficam no ledger e podem ser auditados por qualquer empresa.

### Itens do quadro da sessão

| Item | Implementação no V3 |
|---|---|
| `add token` | menu “Recarregar conta”; pagamento por cartão fictício e emissão assinada `emitir_creditos` |
| blockchain com tokens | saldos, escrows, emissões e liquidações encadeados e replicados |
| registros de viagens | `registrar_viagem`, assinado pelo motorista com as presenças |
| iniciar corrida | o passageiro abre “Minhas reservas” e informa ao motorista o código da carona |
| avaliações | evento assinado e permitido somente após viagem comprovada |
| impedir adulteração | Ed25519, nonce, hashes predecessores e auditoria na inicialização |

## Como o ledger funciona

Cada registro contém o comando assinado, os hashes anteriores dos recursos afetados, o hash do novo registro e o instante de confirmação. Para inserir um comando:

1. cada réplica valida assinatura, identidade, nonce e regra de negócio;
2. os recursos envolvidos são bloqueados durante o `prepare`;
3. duas das três réplicas precisam aceitar;
4. o comando é confirmado nas réplicas preparadas;
5. a réplica que esteve fora sincroniza os registros ao retornar.

São rejeitados: assinatura inválida, chave diferente da identidade registrada, nonce repetido, saldo insuficiente, alteração do histórico, pagamento duplicado, escrow incompatível e reputação sem participação comprovada.

Detalhes: [docs/LEDGER.md](docs/LEDGER.md) e [docs/SEGURANCA.md](docs/SEGURANCA.md).

## Organização

```text
cliente/       terminal do passageiro
motorista/     terminal do motorista
servidor/      TCP, REST, reservas, recuperação e integração do ledger
ledger/        comandos, assinaturas, validação, estado e persistência
comum/         protocolo e identidade compartilhados
preparador/    criação do itinerário distribuído da demonstração
simulador/     concorrência, métricas e injeção de falhas
terminal/      utilitários dos menus
scripts/       preparação, testes e validação da entrega
docs/          documentação técnica e roteiro de apresentação
dados/         estado isolado de cada empresa
logs/          logs isolados de cada empresa
identidades/   chaves privadas locais; não versionar
```

## Execução com Docker

Requisitos: Docker Desktop/Engine e Docker Compose v2.

```powershell
docker compose build
docker compose up -d empresa-a empresa-b empresa-c
docker compose ps
```

| Empresa | TCP | REST |
|---|---:|---:|
| CaronasGo | 9001 | 8081 |
| LulaTransportes | 9002 | 8082 |
| TetraCaronas | 9003 | 8083 |

Preparar as três caronas da apresentação:

```powershell
.\scripts\preparar-demonstracao.ps1 -Data "2026-12-05"
```

Abrir os clientes da CaronasGo:

```powershell
docker compose run --rm --no-deps motorista
docker compose run --rm --no-deps cliente
```

Crie contas novas pelos menus para que as identidades criptográficas sejam geradas. A carteira começa zerada; no terminal do passageiro, use “Recarregar conta” para simular um pagamento e adquirir tokens.

### Recarga simulada

1. O passageiro informa um valor entre R$ 1,00 e R$ 10.000,00.
2. A tela mostra o cartão acadêmico fictício `**** 4242`; nenhum dado real é solicitado.
3. Após a confirmação, o servidor simula a aprovação.
4. A empresa assina `emitir_creditos` e submete a emissão ao quórum do ledger.
5. Uma referência única impede que a mesma recarga seja creditada duas vezes.

Auditar uma réplica:

```powershell
Invoke-RestMethod http://127.0.0.1:8081/api/v1/ledger/audit
```

Encerrar com `docker compose down`. Dados, logs e identidades continuam nos diretórios montados. Mais opções: [DOCKER.md](DOCKER.md).

## Execução pelo código-fonte

Requisitos: Go 1.26 ou versão compatível com o `go.mod`.

```powershell
go run ./servidor
go run ./motorista
go run ./cliente
```

Por padrão, os clientes usam `127.0.0.1:9000`. Altere com `VAIJUNTO_SERVER`.

## Testes e validação

```powershell
.\scripts\validar-entrega.ps1
```

Sem Docker instalado: `.\scripts\validar-entrega.ps1 -SemDocker`.

Teste integrado com Docker, concorrência e falha de empresa:

```powershell
.\scripts\testar-docker-completo.ps1 -Data "2026-12-05"
```

A suíte cobre reserva local e distribuída, disputa do último assento, falha e recuperação, quórum 2 de 3, sincronização atrasada, assinatura inválida, nonce repetido, gasto duplo, liquidação para vários motoristas, cancelamentos, reputação, adulteração do ledger e o fluxo completo.

Comandos diretos:

```powershell
go vet ./...
go test -count=1 ./...
go build ./...
```

## Configuração

| Variável | Padrão | Finalidade |
|---|---|---|
| `VAIJUNTO_ADDR` | `:9000` | endereço TCP dos clientes |
| `VAIJUNTO_REST_ADDR` | `:8080` | endereço REST do consórcio |
| `VAIJUNTO_REST_TIMEOUT` | `2s` | timeout por chamada entre empresas |
| `VAIJUNTO_PARES` | vazio | pares `id=url` separados por vírgula |
| `VAIJUNTO_EMPRESA_ID` | `vaijunto` | ID estável da empresa |
| `VAIJUNTO_EMPRESA_NOME` | `VaiJunto` | nome exibido |
| `VAIJUNTO_DADOS_DIR` | `dados/<id>` | dados exclusivos da empresa |
| `VAIJUNTO_LOGS_DIR` | `logs/<id>` | logs exclusivos |
| `VAIJUNTO_LEDGER` | `<dados>/ledger.json` | réplica persistente |
| `VAIJUNTO_LEDGER_KEY` | `<dados>/ledger-node-key.json` | chave privada do nó |
| `VAIJUNTO_IDENTIDADES_DIR` | `identidades` | chaves privadas dos clientes |

## API REST principal

| Método | Recurso | Uso |
|---|---|---|
| `GET` | `/api/v1/health` | saúde da empresa |
| `GET` | `/api/v1/consortium/health` | saúde dos pares |
| `GET` | `/api/v1/rides/search` | catálogo local de trechos |
| `POST` | `/api/v1/reservations/prepare` | preparar assentos |
| `POST` | `/api/v1/reservations/commit` | confirmar assentos |
| `POST` | `/api/v1/reservations/abort` | compensar reserva |
| `POST` | `/api/v1/ledger/prepare` | validar e preparar comando |
| `POST` | `/api/v1/ledger/commit` | confirmar comando |
| `POST` | `/api/v1/ledger/abort` | liberar preparação |
| `GET` | `/api/v1/ledger/records` | sincronizar registros |
| `GET` | `/api/v1/ledger/audit` | auditar réplica local |
| `GET` | `/api/v1/ledger/balance?wallet=` | consultar saldo |
| `GET` | `/api/v1/ledger/reputation?user=` | consultar reputação |

Contrato: [docs/API_REST.md](docs/API_REST.md).

## Persistência e limites

Cada empresa mantém `usuarios.json`, `estado.json`, `ledger.json`, `ledger-node-key.json` e `servidor.log`. Escritas críticas usam arquivo temporário, sincronização em disco, backup e troca atômica. Na inicialização, todo o encadeamento do ledger é validado; adulteração interrompe o servidor.

Este é um protótipo acadêmico. Uma implantação pública ainda exigiria TLS/mTLS, gestão externa de segredos, controle de acesso na API, consenso tolerante a falhas bizantinas e banco transacional.

## Documentação

- [Ledger, consenso e regras financeiras](docs/LEDGER.md)
- [Decisões de integração do V2 e do trabalho do colega](docs/INTEGRACAO_V2_COLEGA.md)
- [Segurança e modelo de ameaças](docs/SEGURANCA.md)
- [API REST entre empresas](docs/API_REST.md)
- [Roteiro de apresentação](docs/ROTEIRO_APRESENTACAO.md)
- [Execução em três máquinas](docs/roteiro_inicializacao.md)
- [Simulador](docs/SIMULADOR.md)
- [Docker](DOCKER.md)
