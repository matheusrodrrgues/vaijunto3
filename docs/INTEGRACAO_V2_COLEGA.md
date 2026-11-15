# Decisões de integração do VaiJunto 3

O V3 foi construído por evolução, não por substituição. A arquitetura do seu VaiJunto 2 continua sendo a estrutura principal; as ideias úteis do trabalho do colega entram como uma camada de negócio e auditoria.

## Mantido do seu VaiJunto 2

- três empresas autônomas e sem banco compartilhado;
- TCP entre terminais e a empresa escolhida;
- REST entre empresas;
- busca parcial quando um par está indisponível;
- itinerários formados por trechos de várias empresas;
- reserva distribuída com `prepare`, decisão durável e `commit/abort`;
- idempotência, compensação e recuperação após falha;
- isolamento dos dados e logs por empresa;
- simulador de concorrência e falhas;
- organização por pacotes simples, adequada para explicar em sala.

## Ideias incorporadas e fortalecidas

- identidade criptográfica do usuário;
- carteira de créditos;
- pagamento vinculado à reserva;
- reputação persistente e consultável;
- histórico verificável entre empresas.

Essas ideias foram reforçadas com assinaturas Ed25519 reais, escrow multi-trecho, nonce contra repetição, hashes encadeados por recurso, consenso 2 de 3, sincronização de réplica, detecção de adulteração e testes de ponta a ponta.

## O que não foi alterado

O ledger não virou dono das caronas nem coordenador central. Cada empresa continua decidindo sobre seus assentos, e o servidor do passageiro continua coordenando somente a reserva em andamento. Essa escolha mantém a apresentação do sistema distribuído clara:

```text
estado operacional da carona  -> empresa proprietária + 2PC do V2
valor e reputação compartilhados -> ledger replicado do V3
```

## Resultado

O projeto preserva a maturidade do V2 e acrescenta as exigências do Problema 3 sem misturar responsabilidades. É possível apresentar primeiro a distribuição das caronas e depois a blockchain permissionada, como duas camadas cooperando no mesmo fluxo.
