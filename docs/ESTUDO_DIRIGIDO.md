# Estudo dirigido do VaiJunto 3, pasta por pasta

Abra o projeto no editor e siga a numeração. Cada link aponta para a primeira linha do trecho. No editor, use **Ctrl+G** e digite o número indicado. Ao terminar cada arquivo, diga em voz alta o que a função recebe, o que ela muda e para onde passa o trabalho.

No Problema 2, vocês já tinham clientes TCP, servidores que trocam pedidos por REST e uma reserva que precisa reunir assentos de empresas diferentes. O Problema 3 aproveita esse caminho e acrescenta carteira, assinaturas, bloqueio de créditos, confirmação de presença e reputação. O exercício das seções 1 a 5 é seguir essas mudanças dentro da arquitetura que vocês já conhecem.

## 1. `cliente/` e `motorista/` — comece pelo terminal

### `cliente/` — o lado do passageiro

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [main.go, linha 13](../cliente/main.go#L13) → [menu.go, linha 9](../cliente/menu.go#L9) | Comece na conexão com o servidor e encontre o menu que despacha buscar, reservar, consultar saldo, recarregar e avaliar. Escolha uma opção e reconheça a função chamada. |
| [login.go, linhas 18–84](../cliente/login.go#L18) e [apoio.go, linhas 10–29](../cliente/apoio.go#L10) | No login, veja como a conexão recebe os dados da sessão e recupera a identidade local. No cadastro, veja a preparação da identidade. No arquivo de apoio, encontre a verificação usada pelas opções que exigem login. |
| [busca.go, linha 10 em diante](../cliente/busca.go#L10) | Siga a leitura de origem, destino e data, a troca TCP e a escolha do itinerário. Da opção escolhida, entre em `confirmarReserva`. |
| [reservas.go, linhas 13–61](../cliente/reservas.go#L13) | Separe os três momentos: converter os trechos em beneficiários, montar e assinar o comando de escrow e enviá-lo junto com o ID do itinerário. A assinatura liga o pedido financeiro à identidade do passageiro. |
| [reservas.go, linhas 62–136](../cliente/reservas.go#L62) e [linha 150 em diante](../cliente/reservas.go#L150) | Veja onde o código de embarque aparece na consulta e como o passageiro escolhe qual reserva cancelar. Guarde a ação enviada ao servidor para localizar o caso correspondente em `rede.go`. |
| [ledger.go, linhas 13–66](../cliente/ledger.go#L13) e [linhas 67–144](../cliente/ledger.go#L67) | Compare a consulta de saldo com a recarga: na recarga o passageiro informa o valor e confirma um pagamento simulado. Depois veja como avaliação ou denúncia vira um comando assinado ligado a um itinerário. |

### `motorista/` — o lado do motorista

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [main.go, linha 13](../motorista/main.go#L13), [menu.go, linha 9](../motorista/menu.go#L9), [login.go, linhas 15–79](../motorista/login.go#L15) e [apoio.go, linhas 10–29](../motorista/apoio.go#L10) | Faça a mesma leitura do passageiro, seguindo conexão, sessão e menu. Localize os atalhos para publicar carona e iniciar corrida. |
| [caronas.go, linhas 11–78](../motorista/caronas.go#L11) e [linha 79 em diante](../motorista/caronas.go#L79) | Primeiro veja a publicação e a listagem das próprias caronas. Na segunda parte, veja como o motorista escolhe uma carona para listar passageiros, cancelar ou reutilizar a seleção em outras opções. |
| [viagens.go, linhas 12–89](../motorista/viagens.go#L12) | Acompanhe a seleção da carona, a lista de embarques e a entrada dos códigos. O motorista pede o código de cada passageiro que chegou. O cliente do motorista assina o registro do início com presentes e ausentes. |
| [viagens.go, linha 90 em diante](../motorista/viagens.go#L90) e [ledger.go, linhas 11–30](../motorista/ledger.go#L11) | Veja como concluir a mesma carona e onde o motorista consulta saldo ou reputação após a operação. A confirmação de presença e a conclusão geram eventos distintos. |

**Antes de avançar.** Abram os dois terminais e apontem de onde sai o código de embarque e em qual terminal ele é digitado. Esta parte entra nos itens 4, 5, 7 e 8 do barema.

## 2. `comum/` e `terminal/` — leia o que circula entre os processos

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [comum/conexao.go, linhas 16–52](../comum/conexao.go#L16) e [linhas 53–92](../comum/conexao.go#L53) | `ConexaoTCP` reúne conexão, sessão e identidade. `Enviar` serializa o acesso à conexão, cria o ID da requisição e usa JSON para enviar o pedido e receber a resposta. |
| [comum/protocolo.go, linhas 41–68](../comum/protocolo.go#L41) e [linhas 98–137](../comum/protocolo.go#L98) | Leia o envelope `Pedido` e a `Resposta` antes dos dados específicos. Compare confirmação de reserva, início da corrida e recarga. Todos atravessam a mesma conexão, cada um com seus próprios campos. |
| [comum/modelos.go, linhas 8–58](../comum/modelos.go#L8) | Leia nesta ordem: `Carona`, `Trecho`, `Itinerario` e `Reserva`. A carona pertence a uma empresa, o itinerário reúne trechos e a reserva registra a contratação desse itinerário. |
| [comum/rest.go, linhas 63–96](../comum/rest.go#L63) | Compare os dados de preparação, identificação da transação e invalidação. Eles passam entre empresas e carregam o ID necessário para retomar uma operação. |
| [comum/identidade.go, linhas 23–72](../comum/identidade.go#L23) | Veja onde o cliente gera, salva e carrega o par de chaves. A chave privada fica no terminal da conta e a pública permite verificar sua assinatura. |
| [terminal/terminal.go, linhas 20–91](../terminal/terminal.go#L20) | Reconheça a leitura de texto, opções, dinheiro e datas. Localize a conversão da entrada monetária para a menor unidade antes de seguir para a carteira. |

**Próximo clique.** Encontre `AcaoConfirmarReserva` em `protocolo.go` e abra o [caso correspondente em rede.go, linha 121](../servidor/rede.go#L121). Façam a mesma passagem para a recarga e o embarque.

## 3. `servidor/` — entenda a base do Problema 2

### Entrada, configuração e estado

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [main.go, linhas 12–46](../servidor/main.go#L12) e [linha 46 em diante](../servidor/main.go#L46) | O processo inicializa o estado da empresa, associa o ledger na linha 37 e abre dois serviços. O TCP atende os terminais e a API REST atende a comunicação entre empresas e as consultas HTTP. |
| [configuracao.go, linhas 46–112](../servidor/configuracao.go#L46) | Localize o ID da empresa, endereços de escuta e configuração dos pares. Compare o nó de uma empresa com os endereços HTTP que ela usa para alcançar as outras. |
| [estrutura.go, linhas 12–99](../servidor/estrutura.go#L12) | Identifique o cadastro e o estado de domínio da empresa. Depois, diferencie a estrutura da empresa que prepara seus assentos e a estrutura da empresa que coordena a reserva inteira. |
| [rede.go, linhas 14–62](../servidor/rede.go#L14) e [63–196](../servidor/rede.go#L63) | Siga `Accept`, a goroutine da conexão e a leitura do pedido. No despacho, marque busca na linha 113, reserva na 121, recarga na 145, início na 161 e conclusão na 177. |
| [estado_json.go, linhas 17–49](../servidor/estado_json.go#L17), [50–109](../servidor/estado_json.go#L50) e [110–157](../servidor/estado_json.go#L110) | Leia primeiro o formato do snapshot do negócio, seguido do carregamento e da gravação. Um reinício precisa recuperar caronas, reservas e decisões pendentes. O arquivo do ledger é tratado em outro pacote. |
| [usuarios_json.go, linhas 28–75](../servidor/usuarios_json.go#L28), [autenticacao.go, linhas 17–126](../servidor/autenticacao.go#L17) e [127–145](../servidor/autenticacao.go#L127) | Siga o cadastro local, o hash bcrypt da senha e a criação da sessão. Depois, aponte onde um token passa a identificar o usuário autenticado. A sessão permite usar a aplicação e a assinatura autoriza comandos do ledger. |
| [logs.go, linhas 16–36](../servidor/logs.go#L16) e [auxiliares.go, linhas 11–17](../servidor/auxiliares.go#L11) | Reconheça os logs que ajudam a acompanhar a demonstração, a normalização de texto e o auxílio para copiar estruturas. Volte às funções chamadoras quando precisar entender o efeito no fluxo. |

### Publicação e busca entre empresas

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [caronas.go, linhas 13–106](../servidor/caronas.go#L13) e [129–224](../servidor/caronas.go#L129) | Veja onde a empresa valida e cadastra uma carona. No cancelamento, acompanhe como caronas e reservas afetadas entram no fluxo de invalidação. |
| [busca.go, linhas 45–150](../servidor/busca.go#L45), [151–208](../servidor/busca.go#L151) e [209–241](../servidor/busca.go#L209) | Siga o pedido do passageiro, a coleta de arestas locais e remotas e a montagem dos caminhos. Uma aresta representa um trecho utilizável entre duas cidades. A função final transforma caminhos em itinerários que o terminal consegue apresentar. |
| [cliente_rest.go, linhas 36–105](../servidor/cliente_rest.go#L36) e [204–238](../servidor/cliente_rest.go#L204) | Veja quem consulta os pares e como o cliente HTTP monta e envia uma chamada. Identifique o tratamento dado às respostas remotas. |
| [api_rest.go, linhas 26–55](../servidor/api_rest.go#L26) e [353–385](../servidor/api_rest.go#L353) | Comece pelo registro das rotas. Vá até o handler da busca local e observe como um nó responde a outro. Localize também a rota que vocês podem consultar para demonstrar que um nó está disponível. |

**Checkpoint do barema, item 1.** Desenhem o caminho `terminal → TCP da empresa A → REST das empresas B e C` e apontem um arquivo para cada seta. Esta é a base do V2 sobre a qual o V3 foi construído.

## 4. `servidor/` — siga a reserva, o dinheiro e a corrida

### Assentos, escrow e falhas

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [reservas.go, linhas 19–97](../servidor/reservas.go#L19) e [98–147](../servidor/reservas.go#L98) | Comece pela escolha entre confirmação local e distribuída. Veja a persistência local e a reconciliação da situação dos créditos ao listar as reservas. Agora siga o ramo distribuído. |
| [coordenador_reserva.go, linhas 43–88](../servidor/coordenador_reserva.go#L43), [89–135](../servidor/coordenador_reserva.go#L89) e [136–175](../servidor/coordenador_reserva.go#L136) | Primeiro a empresa confere a sessão e marca o itinerário em processamento. Depois prepara os assentos em cada participante, persiste a decisão e submete o escrow ao ledger. Por fim aplica o commit dos assentos e conclui a reserva. Leia os retornos de recuperação junto com o caminho de sucesso. |
| [coordenador_reserva.go, linhas 176–226](../servidor/coordenador_reserva.go#L176) e [cliente_rest.go, linhas 127–173](../servidor/cliente_rest.go#L127) | Veja como os trechos são agrupados por empresa e como o coordenador prepara, confirma ou aborta uma operação remota. Acompanhe o mesmo ID desde a chamada até o participante. |
| [api_rest.go, linhas 222–279](../servidor/api_rest.go#L222) e [300–352](../servidor/api_rest.go#L300) | Abra os handlers de prepare, commit, abort e consulta de status. Veja como a API recebe a chave de idempotência e conecta a chamada HTTP à lógica de transações. |
| [transacoes.go, linhas 21–97](../servidor/transacoes.go#L21), [98–149](../servidor/transacoes.go#L98) e [183–245](../servidor/transacoes.go#L183) | No participante, localize a preparação da vaga, a confirmação e o aborto. Depois veja o que é recuperado do disco e quando os preparos expiram. |
| [recuperacao_coordenador.go, linhas 18–75](../servidor/recuperacao_coordenador.go#L18), [76–126](../servidor/recuperacao_coordenador.go#L76), [177–235](../servidor/recuperacao_coordenador.go#L177) e [236 em diante](../servidor/recuperacao_coordenador.go#L236) | Veja a decisão persistida e a marca de escrow confirmado. Siga a consulta ao participante quando a resposta de commit se perde. Se o preparo se perdeu, encontre a decisão de abortar, a compensação do escrow e a rotina que retoma pendências. |

**Pare aqui para o item 5 do barema.** Expliquem dois controles pelo código. A reserva exige a preparação de todos os participantes envolvidos. A movimentação financeira exige o quórum do ledger. Se a empresa que tem um trecho ficar indisponível, a existência de quórum financeiro por si só não confirma o itinerário.

### Pagamento, início, conclusão e cancelamento

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [pagamentos.go, linhas 12–79](../servidor/pagamentos.go#L12) e [95–148](../servidor/pagamentos.go#L95) | Compare a ordem de escrow assinada pelo passageiro com a recarga simulada assinada pelo nó. Antes de aceitar uma ordem, o servidor confere se ela corresponde ao usuário e ao itinerário, incluindo seus beneficiários. |
| [viagens.go, linhas 13–36](../servidor/viagens.go#L13), [37–111](../servidor/viagens.go#L37) e [112 em diante](../servidor/viagens.go#L112) | Siga a lista de embarques, a validação de presença e a publicação do início. Depois, na conclusão, acompanhe o evento que marca a carona finalizada. Abra `ledger/acertos.go` para ver quando os repasses são liberados. |
| [reservas.go, linhas 148–209](../servidor/reservas.go#L148), [coordenador_reserva.go, linha 241 em diante](../servidor/coordenador_reserva.go#L241) e [pagamentos.go, linhas 209–216](../servidor/pagamentos.go#L209) | Compare o cancelamento local e o distribuído. Siga a devolução dos assentos e procure o modo de cancelamento enviado ao ledger. O acerto financeiro é calculado a partir dos dados do escrow. |
| [cancelamento_distribuido.go, linhas 16–101](../servidor/cancelamento_distribuido.go#L16) e [102–164](../servidor/cancelamento_distribuido.go#L102) | Quando a carona de uma empresa invalida reservas coordenadas fora dela, acompanhe como o aviso é enviado, guardado como pendência e tentado novamente. |
| [pagamentos.go, linhas 149–208](../servidor/pagamentos.go#L149) | Siga a entrada de avaliações e denúncias até a submissão do comando. Depois compare a escrita de um evento de reputação com sua consulta. |

## 5. `servidor/ledger_distribuido.go` e `ledger/` — priorize para a banca

### `servidor/ledger_distribuido.go` — onde os nós chegam a uma decisão

1. **[Linhas 59–123](../servidor/ledger_distribuido.go#L59).** Acompanhe a abertura do store, a chave persistente de cada empresa e o ciclo de sincronização. No laboratório, os endereços dos pares configurados servem de base para obter suas chaves públicas.
2. **[Linhas 124–178](../servidor/ledger_distribuido.go#L124).** Veja o registro da identidade do nó e a diferença entre criar um comando no servidor, submeter um comando e preparar o voto. Um comando assinado e um voto do nó têm papéis distintos.
3. **[Linhas 179–233](../servidor/ledger_distribuido.go#L179).** Leia devagar. O proponente monta sua proposta, chama os pares, compara o hash que cada um retornou e coleta os votos. Após a confirmação local, distribui o certificado aos demais.
4. **[Linhas 234–251](../servidor/ledger_distribuido.go#L234).** Aponte a fórmula da maioria. Com três empresas configuradas, duas chaves de nós distintas com assinaturas válidas sobre o mesmo hash formam um certificado. O registro é então entregue a `Store.Importar`.
5. **[Linhas 329–358](../servidor/ledger_distribuido.go#L329).** Acompanhe a recuperação depois que um nó volta. O nó consulta o histórico dos pares e tenta importar os registros. A ordem depende do encadeamento por recurso.
6. **[api_rest.go, linhas 56–147](../servidor/api_rest.go#L56).** Cruze as chamadas com os handlers de prepare, chave pública, commit, abort e histórico. Encontre o ponto que recebe o registro certificado em outra empresa.

Para os itens **1–3**, expliquem a escolha feita no projeto: Go e um ledger próprio permissionado com votação majoritária. O barema admite ledger próprio. O modelo do laboratório usa pares conhecidos e tem como cenário principal falhas de parada e retorno de nó. Uma operação do ledger precisa de maioria e um itinerário ainda depende das empresas que oferecem seus trechos.

### `ledger/modelos.go`, `voto.go` e `embarque.go` — o que cada mecanismo verifica

| Abra o arquivo e leia | Acompanhe no código |
| --- | --- |
| [modelos.go, linhas 17–118](../ledger/modelos.go#L17) | Leia os tipos de operação, comando, registro, saldo, escrow e viagem. Localize os campos do autor e do nonce no comando e os hashes e votos no registro. |
| [modelos.go, linhas 199–269](../ledger/modelos.go#L199) e [linha 270 em diante](../ledger/modelos.go#L270) | Veja a assinatura Ed25519 do comando, os bytes sobre os quais ela é calculada e a verificação. Depois veja os dados que entram no cálculo do hash do registro. Alterar um dado coberto muda o hash esperado. |
| [voto.go, linhas 9 e 17](../ledger/voto.go#L9) | Uma função assina o hash com a chave do nó e a outra confere a assinatura usando a chave pública. Volte à linha 234 de `ledger_distribuido.go` para ver a contagem. |
| [embarque.go, linhas 14 e 21](../ledger/embarque.go#L14) | Encontre a derivação do código por HMAC e o hash usado na verificação. Compare com as validações em [store.go, linhas 411–450](../ledger/store.go#L411). |

### `ledger/store.go` — o que acontece com o estado

1. **[Linhas 45–77](../ledger/store.go#L45).** Siga a abertura do arquivo e a reconstrução do estado a partir dos registros. Anote o ponto em que o histórico passa a determinar os saldos atuais.
2. **[Linhas 86–128](../ledger/store.go#L86) e [129–148](../ledger/store.go#L129).** `Preparar` valida e trava os recursos que o comando usa. `Proposta` incorpora o hash anterior de cada recurso. Aponte a trava da carteira ao explicar duas reservas concorrentes.
3. **[Linhas 188–254](../ledger/store.go#L188).** `Importar` verifica as dependências e o hash, grava o snapshot e então aplica o registro. Distinga este trecho de `receberCertificado` no servidor, responsável por conferir o quórum.
4. **[Linhas 255–320](../ledger/store.go#L255) e [321–352](../ledger/store.go#L321).** Leia as validações gerais de assinatura e nonce, depois a regra de emissão com referência de recarga e a regra de escrow com saldo disponível suficiente. Cada controle protege uma parte do problema de gasto duplo.
5. **[Linhas 353–410](../ledger/store.go#L353), [411–483](../ledger/store.go#L411) e [492–603](../ledger/store.go#L492).** Passe pelas regras de liquidação e cancelamento e depois por viagem, conclusão e reputação. Na seleção de recursos, veja onde duas operações sobre a mesma carteira, viagem ou escrow passam a depender da mesma ponta do histórico.
6. **[Linhas 604–682](../ledger/store.go#L604).** Agora olhe as mudanças de estado: emissão aumenta o disponível, escrow transfere disponível para bloqueado, liquidação paga beneficiários e cancelamento aplica a devolução calculada. Os eventos da viagem e da reputação também ficam projetados no store.
7. **[Linhas 839–890](../ledger/store.go#L839) e [891 em diante](../ledger/store.go#L891).** Compare a lista de passageiros esperados com `prontoParaLiquidarSemLock`. Em seguida veja as leituras de histórico e reputação e a auditoria que reexecuta o histórico.

### `ledger/acertos.go` — calcule antes de mostrar a tela

1. **[Linhas 9–32](../ledger/acertos.go#L9).** Acompanhe a resolução do escrow e localize a distribuição do valor entre passageiro e beneficiários.
2. **[Linhas 33–51](../ledger/acertos.go#L33).** Siga o cancelamento a partir do horário persistido do primeiro trecho. Um cancelamento pelo passageiro a menos de 24 horas de uma reserva de R$ 105,00 resulta em R$ 84,00 de devolução e R$ 21,00 de retenção. Confiram também o ramo de devolução integral.
3. **[Linhas 52–73](../ledger/acertos.go#L52) e [74 em diante](../ledger/acertos.go#L74).** Veja o tratamento de ausência, o registro de reputação e a consulta aos repasses. Para o item 7, a reputação fica vinculada à carteira registrada. A migração automática para outra carteira é uma limitação da implementação atual.

**Exercício dos itens 4–8.** Recarreguem R$ 150,00 e reservem um itinerário de R$ 105,00 com trechos de R$ 25,00, R$ 35,00 e R$ 45,00. No papel, calculem R$ 45,00 disponíveis e R$ 105,00 bloqueados. Depois marquem presença e concluam as caronas envolvidas. Confiram R$ 45,00 disponíveis, bloqueado zerado e os repasses correspondentes a cada trecho.

### Revisão com o editor aberto — siga uma reserva linha por linha

1. Em [cliente/reservas.go, linha 36](../cliente/reservas.go#L36), o passageiro deriva o código para aquela carona. Na linha 37, adiciona o motorista, o valor do trecho e o hash do código à lista de beneficiários. Na linha 39, assina uma única ordem com todos os trechos e, na 44, envia a confirmação por TCP.
2. Em [servidor/rede.go, linha 121](../servidor/rede.go#L121), o servidor identifica a ação e repassa o pedido. Em [servidor/reservas.go, linha 19](../servidor/reservas.go#L19), veja onde ele escolhe o ramo distribuído.
3. Em [servidor/coordenador_reserva.go, linha 63](../servidor/coordenador_reserva.go#L63), o itinerário passa a ficar em processamento. Na linha 101 começa a escolha entre preparar o assento localmente e pedir a preparação pela API remota. Na linha 112 o coordenador grava sua decisão e, na linha 126, submete o bloqueio do dinheiro.
4. Em [servidor/ledger_distribuido.go, linha 206](../servidor/ledger_distribuido.go#L206), só entra na contagem a resposta do par esperado cujo hash coincide com o da proposta e cujo voto confere. Na linha 235 a função calcula a maioria e, na linha 249, a entrega ao store. Em [ledger/store.go, linha 618](../ledger/store.go#L618), veja a mudança do saldo para bloqueado.
5. De volta a [servidor/coordenador_reserva.go, linha 130](../servidor/coordenador_reserva.go#L130), o coordenador registra que o escrow foi confirmado. Na linha 136 ele confirma os assentos e, na linha 165, conclui a reserva. Se o servidor cair nesse intervalo, abra [servidor/recuperacao_coordenador.go, linha 276](../servidor/recuperacao_coordenador.go#L276) e acompanhe como a decisão gravada orienta a retomada.
6. Depois da reserva, o passageiro lê o código em [cliente/reservas.go, linha 83](../cliente/reservas.go#L83) e fala com o motorista. Em [servidor/viagens.go, linha 88](../servidor/viagens.go#L88), o servidor compara o hash do código informado com o esperado. Na [linha 112](../servidor/viagens.go#L112) começa a conclusão da carona. Termine em [ledger/store.go, linha 868](../ledger/store.go#L868) e explique quais conclusões o ledger ainda precisa ver antes de liberar o repasse.

## 6. `preparador/`, `simulador/`, testes e Docker — mostre onde verificar

| Abra o arquivo e leia | O que demonstrar |
| --- | --- |
| [servidor/api_rest.go, linhas 137–214](../servidor/api_rest.go#L137) | Para o item 9, correlacionem o histórico de registros, a auditoria, o saldo, os acertos e a reputação. Usem o ID do itinerário ou escrow para seguir a operação e consultem uma segunda réplica após a sincronização. |
| [ledger/store_test.go, linhas 89–115](../ledger/store_test.go#L89) e [linha 116 em diante](../ledger/store_test.go#L116) | Para os itens 3, 4, 5 e 10, mostrem as asserções sobre assinatura forjada, preparações financeiras concorrentes e repasse depois de todas as caronas necessárias. Localizem também o caso que altera o arquivo persistido. |
| [servidor/ledger_distribuido_test.go, linha 15 em diante](../servidor/ledger_distribuido_test.go#L15) e [recuperacao_coordenador_test.go, linhas 17, 82 e 153](../servidor/recuperacao_coordenador_test.go#L17) | Para os itens 2, 5 e 10, leiam separadamente quórum, estorno, reinício do coordenador e perda da resposta de commit. Antes de rodar cada teste, prevejam qual estado deve ser preservado. |
| [preparador/main.go, linhas 23–68](../preparador/main.go#L23) e [69–132](../preparador/main.go#L69) | Veja a preparação dos usuários e caronas da demonstração. O cenário deve permitir repetir a busca e exercitar os caminhos locais e remotos. |
| [simulador/main.go, linha 11](../simulador/main.go#L11), [configuracao.go, linha 40](../simulador/configuracao.go#L40) e [execucao.go, linhas 54, 129, 250 e 281](../simulador/execucao.go#L54) | Veja a configuração de alvos, o grupo de goroutines, o que cada passageiro faz, a indução de falha e as verificações finais. Consulte [relatorio.go, linha 47](../simulador/relatorio.go#L47) para distinguir métricas do simulador das respostas dos servidores. |
| [compose.yaml, linhas 8–61](../compose.yaml#L8), [Dockerfile.servidor, linha 1](../Dockerfile.servidor#L1) e [scripts/iniciar-empresa.sh, linhas 14 e 42](../scripts/iniciar-empresa.sh#L14) | Para o item 11, aponte como cada empresa recebe ID, pares e armazenamento. O Compose serve para o ensaio local. Para evidenciar o requisito físico, façam a execução em três computadores Docker e identifiquem cada host nos terminais. |

### Ensaio da dupla

1. **Primeira passada, com o código aberto.** Uma pessoa faz a reserva no terminal e a outra aponta TCP, coordenador, participantes e ledger. Troquem os papéis para embarque e conclusão.
2. **Segunda passada, com falha.** Derrubem um nó e mostrem uma operação com quórum entre os dois restantes. Mostrem no retorno como a réplica recupera o histórico. Para a demonstração de adulteração, usem o teste ou uma cópia descartável do arquivo de ledger.
3. **Terceira passada, com evidências.** Peguem uma reserva completa e mostrem o saldo antes e depois, quem recebeu os repasses e os registros em outra réplica. Depois repitam o cancelamento e expliquem o acerto pela regra que acabaram de ler.
4. **Última passada, nos três computadores.** Sigam o [roteiro de inicialização](roteiro_inicializacao.md) e o [roteiro de apresentação](ROTEIRO_APRESENTACAO.md). Para revisar as setas entre etapas, usem os diagramas do [README](../README.md).
