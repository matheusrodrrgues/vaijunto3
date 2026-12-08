# Validação do VaiJunto 3 no laboratório

Use este roteiro depois de subir uma empresa Docker em cada computador. Faça o ensaio com dados de demonstração. Reserve uma data para a demonstração manual e outra, ainda sem reservas, para o simulador.

## 1. Identificar os três computadores

Em cada máquina, rode `hostname`, `hostname -I`, `git rev-parse --short HEAD` e `docker ps`. Guarde a saída para demonstrar que os três servidores estão em computadores distintos. Use os [comandos de inicialização do README](../README.md#execução-em-três-computadores) para iniciar cada empresa.

Na máquina A, preencha os IPs na ordem lógica das empresas. Os endereços abaixo foram usados no ensaio anterior.

```bash
IP_A=172.16.201.10
IP_B=172.16.201.8
IP_C=172.16.201.6
REST="empresa-a=http://${IP_A}:8080,empresa-b=http://${IP_B}:8080,empresa-c=http://${IP_C}:8080"
TCP="empresa-a=${IP_A}:9000,empresa-b=${IP_B}:9000,empresa-c=${IP_C}:9000"
mkdir -p relatorios

for ip in "$IP_A" "$IP_B" "$IP_C"; do
  curl -fsS --connect-timeout 3 "http://${ip}:8080/api/v1/consortium/health"
  echo
done
```

Cada resposta deve indicar `online` e mostrar os outros dois pares com `disponivel: true`. Se o script reutilizou um contêiner antigo, confira a configuração com `docker inspect` e use a ordem atual dos IPs ao recriá-lo.

## 2. Testes automatizados por critério

Execute os testes antes do ensaio. Eles usam identidades e arquivos temporários.

```bash
go test ./ledger -run 'Test(AssinaturaNonce|RepasseAguarda|LedgerAdulterado|RedeCalcula)' -count=1 -v
go test ./servidor -run 'Test(FluxoCompleto|LedgerDistribuido|RecuperacaoEstorna|RespostaDeCommitPerdida)' -count=1 -v
go test ./... -count=1
```

| Evidência | O que observar |
| --- | --- |
| Gasto duplo e identidade | O segundo preparo conflita com o primeiro. Após a confirmação, repetir o nonce é recusado. Com nonce novo, a tentativa ainda é recusada pelo saldo insuficiente. O fluxo também recusa pagamento e avaliação com a chave de outra pessoa. |
| Pagamento | Após a primeira e a segunda carona, o escrow segue bloqueado. A terceira conclusão credita os três motoristas de uma vez. |
| Adulteração | O teste de arquivo recusa a abertura. O teste de rede recusa histórico com hash alterado ou só um voto. |
| Falhas | Com um nó fora há maioria; com dois fora a operação é recusada. A réplica recuperada volta a validar e fornecer o histórico. |
| Reserva interrompida | O coordenador retoma uma decisão persistida, consulta o participante se a resposta de commit se perdeu e estorna os créditos se a reserva precisar ser abortada. |

## 3. Simular disputa pela última vaga

Com os três servidores de pé, execute na máquina A. A data deve estar livre de caronas anteriores para esta rota.

```bash
DATA_CARGA=$(date -d '+2 days' +%F)
bash scripts/simular-laboratorio.sh "$DATA_CARGA" "$IP_A" "$IP_B" "$IP_C"
```

O script prepara uma vaga por trecho, cria 12 passageiros e distribui a carga entre A, B e C. Aguarde a auditoria final. O esperado é **1 reserva final**, **0 inconsistências** e **`APROVADO: true`**. O JSON deve mostrar os mesmos digests e uma evidência com `bloqueado: 10500` centavos, o identificador do itinerário, o escrow e a carteira vencedora. A contagem de recusas pode variar, porque algumas buscas ocorrem depois que a vaga já acabou.

Os relatórios ficam em `relatorios/laboratorio-*.json` e `relatorios/laboratorio-*.csv`. Anote o ID do itinerário que o simulador imprimiu. A reserva do simulador já ocupa a vaga, então use outra data para embarque e repasse ao vivo.

## 4. Demonstrar o pagamento e as ocorrências

Em outra data de demonstração, prepare uma rota idêntica e guarde as chaves na máquina em que você abrirá as contas do preparador.

```bash
DATA_VIAGEM=$(date -d '+1 day' +%F)
go run ./preparador -data "$DATA_VIAGEM" -empresas "$TCP" -assentos 1
```

Siga a [demonstração do README](../README.md#demonstração-do-fluxo-completo). Use um passageiro novo para observar os valores abaixo. Na hora de iniciar a corrida, use o código da carona de cada empresa.

| Momento | Passageiro | Motoristas |
| --- | --- | --- |
| Recarga de R$ 150,00 | R$ 150,00 disponíveis | Sem repasse |
| Reserva de R$ 105,00 | R$ 45,00 disponíveis e R$ 105,00 reservados | Sem repasse |
| Caronas A e B concluídas | R$ 105,00 seguem reservados | Sem repasse |
| Carona C concluída | R$ 45,00 disponíveis e R$ 0,00 reservados | A recebe R$ 25,00, B recebe R$ 35,00 e C recebe R$ 45,00 |

Registre uma avaliação após o percurso. Para cancelamento, crie outra reserva. Se o passageiro cancela a menos de 24 horas da primeira saída, a rede compara o instante do comando com a saída persistida no escrow. No exemplo de R$ 105,00, ela devolve R$ 84,00 e retém R$ 21,00. Com 24 horas ou mais, devolve integralmente. Para demonstrar ausência, use uma reserva separada, pois a ausência encerra o escrow daquela reserva. A reputação permanece vinculada à carteira original; outra empresa pode consultá-la pelo mesmo ID.

## 5. Auditar com a empresa coordenadora desligada

Na A, use terminais separados para auditoria e servidor. Com a rede sincronizada e sem operações novas, exporte o manifesto de chaves públicas e a comparação das réplicas.

```bash
go run ./cmd/auditar -rest "$REST" -salvar-chaves relatorios/chaves-consorcio.json > relatorios/auditoria-replicas.json
cat relatorios/auditoria-replicas.json
```

Compare os três digests. Os registros independentes podem ter chegado em ordens diferentes; o digest representa o conjunto de IDs e hashes, enquanto o replay verifica a ordem por recurso de cada réplica.

Para o itinerário, use o ID exibido na evidência do simulador ou localize a reserva manual pela carteira em `/api/v1/ledger/audit`. O ID da carteira aparece em **Meu saldo**. As duas consultas abaixo podem ser feitas por **C** depois que A e B forem paradas nos seus próprios computadores, desde que C já tenha se sincronizado.

```bash
read -rp 'ID do itinerário: ' ITINERARIO
read -rp 'ID da carteira: ' CARTEIRA
FONTE_C="empresa-c=http://${IP_C}:8080"
go run ./cmd/auditar -rest "$FONTE_C" -chaves relatorios/chaves-consorcio.json -itinerario "$ITINERARIO" > relatorios/auditoria-itinerario.json
go run ./cmd/auditar -rest "$FONTE_C" -chaves relatorios/chaves-consorcio.json -carteira "$CARTEIRA" > relatorios/auditoria-carteira.json
```

Mostre o status do escrow, os eventos e os valores em centavos. Depois, religue A e B com `docker start empresa-a` e `docker start empresa-b` nos respectivos computadores. O manifesto fixa as três chaves verificadas no laboratório. Uma única fonte pode fornecer um histórico válido porém atrasado; compare com as demais para atestar convergência.

Para provar que a consulta funciona por uma empresa que nem participou da reserva, faça também uma reserva **local na A** com um passageiro e um motorista da A. Depois da sincronização, pare A e B e consulte esse itinerário por C com o mesmo comando.

## 6. Provocar uma falha e conferir o retorno

1. Com todos online, anote o saldo do passageiro da A e guarde a comparação inicial das réplicas.
2. Na C, rode `docker stop empresa-c`. Faça uma **nova recarga** no passageiro da A. A e B formam maioria e o saldo cresce. Uma busca que depende de C pode ficar parcial.
3. Com C ainda parada, na B rode `docker stop empresa-b`. Na A, tente outra recarga. A operação deve ser recusada e o saldo deve continuar com o valor do passo 2.
4. Religue B e C nas respectivas máquinas, aguarde a sincronização e rode novamente o auditor com `-rest "$REST" -chaves relatorios/chaves-consorcio.json`. Registre os digests iguais e confira o saldo da carteira consultando C.

Se quiser demonstrar o efeito de uma interrupção sobre a **reserva**, mantenha C parada durante uma busca de Salvador a Montes Claros. Uma rede com maioria para recarga ainda depende da C para preparar a vaga do seu trecho.

### Registrar a interrupção durante uma carga

Para gerar JSON e CSV da queda durante a concorrência, prepare outra data livre na A e mantenha alguém na máquina C.

```bash
DATA_FALHA=$(date -d '+3 days' +%F)
VAIJUNTO_IDENTIDADES_DIR=identidades/simulacao go run ./preparador -data "$DATA_FALHA" -empresas "$TCP" -assentos 1 -usuario motorista-simulacao
go run ./simulador -data "$DATA_FALHA" -empresas "$TCP" -rest "$REST" \
  -duracao 40s -concorrencia 6 -capacidade 1 -reservas-esperadas 1 -espera-recuperacao 22s \
  -json relatorios/falha-laboratorio.json -csv relatorios/falha-laboratorio.csv
```

Durante a carga, confirme nos logs da empresa coordenadora que a primeira reserva entrou. Na C, rode `docker stop empresa-c`, aguarde cerca de cinco segundos e rode `docker start empresa-c`, enquanto a carga continua. Guarde os logs da C. A saída pode mostrar buscas parciais e erros de conexão durante a janela de parada. O resultado final deve mostrar uma reserva, nenhuma pendência e digests iguais após a sincronização. Os logs marcam a janela de falha, pois a parada foi feita no outro computador.

## 7. Demonstrar a rejeição do histórico adulterado

Faça na máquina C. Primeiro pare o contêiner da empresa. Copie apenas o histórico para um diretório descartável; a chave e os dados de trabalho da empresa permanecem nas pastas originais.

```bash
docker stop empresa-c
AMOSTRA=$(mktemp -d)
docker cp empresa-c:/app/dados/ledger.json "$AMOSTRA/ledger.json"
python3 - "$AMOSTRA/ledger.json" <<'PY'
import json
import sys
from pathlib import Path

arquivo = Path(sys.argv[1])
historico = json.loads(arquivo.read_text(encoding="utf-8"))
ultimo = historico["registros"][-1]
hash_original = ultimo["hash"]
ultimo["hash"] = ("1" if hash_original[0] == "0" else "0") + hash_original[1:]
arquivo.write_text(json.dumps(historico, ensure_ascii=False), encoding="utf-8")
print("Hash alterado na cópia:", ultimo["comando"]["id"])
PY
docker run --rm --network none \
  -v "$AMOSTRA:/app/dados" \
  -e VAIJUNTO_EMPRESA_ID=empresa-c \
  -e VAIJUNTO_DADOS_DIR=/app/dados \
  -e VAIJUNTO_PARES='empresa-a=http://empresa-a:8080,empresa-b=http://empresa-b:8080' \
  vaijunto-servidor
```

O Docker deve retornar erro e o servidor deve registrar que o ledger adulterado foi rejeitado por hash inválido. Na A, faça uma recarga para demonstrar que os dois nós íntegros continuam disponíveis. Na C rode `docker start empresa-c` para voltar com o volume original. Depois compare os digests novamente na A.

## Evidências para guardar

- A identificação das três máquinas e a saída de `docker ps`.
- O `PASS` dos testes de gasto duplo, pagamento, adulteração e quórum.
- O JSON e o CSV da disputa pela última vaga.
- A carteira antes e depois do repasse, o histórico do itinerário e a auditoria por uma única réplica.
- A rejeição do histórico alterado e os digests iguais depois da recuperação.
