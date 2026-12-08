package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"

	"vaijunto/auditoria"
)

func main() {
	if err := executar(); err != nil {
		fmt.Fprintln(os.Stderr, "Auditoria rejeitada:", err)
		os.Exit(1)
	}
}

func executar() error {
	rest := flag.String("rest", "", "fontes no formato empresa=http://host:porta,empresa=http://host:porta")
	carteira := flag.String("carteira", "", "ID da carteira para extrair saldo, eventos e reputação")
	itinerario := flag.String("itinerario", "", "ID do itinerário para extrair escrow, embarques e repasses")
	arquivoChaves := flag.String("chaves", "", "JSON com as chaves públicas de todos os nós do consórcio")
	salvarChaves := flag.String("salvar-chaves", "", "salvar em JSON as chaves públicas conferidas")
	nos := flag.Int("nos", 3, "quantidade de nós configurados no consórcio, mesmo se algum estiver indisponível")
	flag.Parse()

	if *rest == "" || (*carteira != "" && *itinerario != "") || (*arquivoChaves != "" && *salvarChaves != "") {
		return fmt.Errorf("informe -rest, use um filtro por vez e escolha entre carregar ou exportar chaves")
	}
	fontes := make(map[string]string)
	for _, item := range strings.Split(*rest, ",") {
		id, endereco, ok := strings.Cut(strings.TrimSpace(item), "=")
		u, err := url.Parse(endereco)
		if !ok || id == "" || fontes[id] != "" || err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("fonte inválida ou repetida: %q", item)
		}
		fontes[id] = endereco
	}
	ctx := context.Background()
	var chaves map[string]string
	if *arquivoChaves != "" {
		brutos, err := os.ReadFile(*arquivoChaves)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(brutos, &chaves); err != nil {
			return err
		}
	} else {
		var err error
		chaves, err = auditoria.ColetarChaves(ctx, fontes)
		if err != nil {
			return err
		}
	}
	if *nos < 1 || len(chaves) != *nos {
		return fmt.Errorf("consórcio com %d nós precisa de %d chaves públicas, encontrou %d; para consultar menos réplicas use -chaves", *nos, *nos, len(chaves))
	}
	replicas, estado, err := auditoria.Verificar(ctx, fontes, chaves)
	if err != nil {
		return err
	}
	if *salvarChaves != "" {
		brutos, err := json.MarshalIndent(chaves, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*salvarChaves, append(brutos, '\n'), 0o644); err != nil {
			return err
		}
	}
	resultado := struct {
		Auditoria string               `json:"auditoria"`
		Quorum    int                  `json:"quorum"`
		Replicas  []auditoria.Replica  `json:"replicas"`
		Historico *auditoria.Historico `json:"historico,omitempty"`
	}{Auditoria: "válida", Quorum: len(chaves)/2 + 1, Replicas: replicas}
	if *carteira != "" || *itinerario != "" {
		historico, err := auditoria.Consultar(estado, *carteira, *itinerario)
		if err != nil {
			return err
		}
		resultado.Historico = &historico
	}
	saida := json.NewEncoder(os.Stdout)
	saida.SetIndent("", "  ")
	return saida.Encode(resultado)
}
