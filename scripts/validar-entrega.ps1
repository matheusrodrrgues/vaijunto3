param([switch]$SemDocker)

$ErrorActionPreference = "Stop"
$raizProjeto = Split-Path -Parent $PSScriptRoot
Set-Location $raizProjeto

function Executar-Etapa {
    param([string]$Nome, [scriptblock]$Comando)
    Write-Host ""
    Write-Host "=== $Nome ==="
    & $Comando
    if ($LASTEXITCODE -ne 0) { throw "Falha na etapa: $Nome" }
}

Write-Host ""
Write-Host "=== Formatação Go ==="
$caminhosGo = Get-ChildItem -Path auditoria,cliente,cmd,comum,ledger,motorista,preparador,servidor,simulador,terminal -Recurse -Filter "*.go" |
    Select-Object -ExpandProperty FullName
$naoFormatados = & gofmt -l $caminhosGo
if ($LASTEXITCODE -ne 0) { throw "Não foi possível conferir a formatação Go." }
if ($naoFormatados) { throw "Arquivos sem gofmt: $($naoFormatados -join ', ')" }
Executar-Etapa "Análise estática" { go vet ./... }
Executar-Etapa "Testes automatizados" { go test -count=1 -v ./... }
Executar-Etapa "Compilação" { go build ./... }
if (-not $SemDocker) {
    Executar-Etapa "Configuração Docker Compose" { docker compose config --quiet }
} else {
    Write-Host "Validação do Compose ignorada por -SemDocker."
}

Write-Host ""
Write-Host "Validação local concluída sem erros."
Write-Host "Antes da apresentação, execute também o roteiro Docker ou em computadores distintos."
