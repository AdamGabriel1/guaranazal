// guaranazal: marketplace de serviços locais. Prestadores se cadastram (com
// moderação), moradores buscam e avaliam (uma avaliação por navegador).
//
//	guaranazal -addr :8080 -db guaranazal.db -admin-token "$(openssl rand -hex 24)"
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const versao = "2.0.0"

func main() {
	if err := executar(); err != nil {
		log.Fatal(err)
	}
}

func executar() error {
	addr := flag.String("addr", ":8080", "endereço de escuta")
	banco := flag.String("db", "guaranazal.db", "arquivo SQLite")
	token := flag.String("admin-token", os.Getenv("GUARANAZAL_ADMIN_TOKEN"), "token para moderar (vazio = moderação desativada)")
	mostrarVersao := flag.Bool("versao", false, "mostra a versão e sai")
	flag.Parse()
	if *mostrarVersao {
		fmt.Println("guaranazal", versao)
		return nil
	}
	if *token != "" && len(*token) < 16 {
		return errors.New("o token de administrador deve ter pelo menos 16 caracteres")
	}

	store, err := AbrirStore(*banco)
	if err != nil {
		return err
	}
	defer store.Fechar()
	web, err := interfaceWeb()
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           (&Servidor{Store: store, AdminToken: *token}).Rotas(web),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	erroServ := make(chan error, 1)
	go func() { erroServ <- srv.ListenAndServe() }()
	log.Printf("guaranazal %s em %s (banco %s)", versao, *addr, *banco)

	sinal := make(chan os.Signal, 1)
	signal.Notify(sinal, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-erroServ:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-sinal:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	}
}
