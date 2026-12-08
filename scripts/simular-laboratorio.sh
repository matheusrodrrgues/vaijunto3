#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 4 ]]; then
  echo "Uso: bash scripts/simular-laboratorio.sh AAAA-MM-DD IP_A IP_B IP_C" >&2
  exit 2
fi

cd "$(dirname "${BASH_SOURCE[0]}")/.."
data="$1"
ip_a="$2"
ip_b="$3"
ip_c="$4"
tcp="empresa-a=${ip_a}:9000,empresa-b=${ip_b}:9000,empresa-c=${ip_c}:9000"
rest="empresa-a=http://${ip_a}:8080,empresa-b=http://${ip_b}:8080,empresa-c=http://${ip_c}:8080"
saida="relatorios/laboratorio-${data}-$(date +%Y%m%d-%H%M%S)"

for ip in "$ip_a" "$ip_b" "$ip_c"; do
  curl -fsS --connect-timeout 3 --max-time 5 "http://${ip}:8080/api/v1/health"
  echo
done

export VAIJUNTO_IDENTIDADES_DIR="identidades/simulacao"
go run ./preparador -empresas "$tcp" -data "$data" -assentos 1 -usuario motorista-simulacao
go run ./simulador -data "$data" -empresas "$tcp" -rest "$rest" \
  -requisicoes 12 -concorrencia 6 -capacidade 1 -reservas-esperadas 1 -espera-recuperacao 22s \
  -json "${saida}.json" -csv "${saida}.csv"
printf 'Evidências: %s.json e %s.csv\n' "$saida" "$saida"
