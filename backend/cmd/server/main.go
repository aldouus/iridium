package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mail/internal/auth"
	"mail/internal/config"
	"mail/internal/gmail"
	"mail/internal/googleoauth"
	"mail/internal/httpapi"
	"mail/internal/realtime"
	"mail/internal/secret"
	"mail/internal/store/sqlite"
	"mail/internal/worker"
)

func main() {
	cfg := config.FromEnv()
	st, err := sqlite.Open(cfg.DB)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer st.Close()

	box, err := secret.New(cfg.DataKey)
	if err != nil {
		log.Fatalf("data key: %v", err)
	}

	hub := realtime.NewHub()

	var google auth.Google
	var mailer worker.Mailer
	var boxMail httpapi.Mailbox
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		google = googleoauth.New(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.OAuthRedirect)
		gc := gmail.New()
		mailer = gc
		boxMail = gc
	} else {
		log.Print("GOOGLE_CLIENT_ID/SECRET unset — OAuth and Gmail send/draft stay disabled")
	}

	authSvc := auth.New(st, google, cfg.AppOrigin)
	authSvc.Box = box
	api := httpapi.New(cfg, st, hub, authSvc)
	api.Mail = boxMail
	jobs := worker.New(st, hub, authSvc, mailer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpSrv := &http.Server{Addr: cfg.Addr, Handler: api.Engine()}
	go jobs.Run(ctx)
	errc := make(chan error, 1)
	go func() {
		log.Printf("mail backend listening on %s", cfg.Addr)
		errc <- httpSrv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdown)
}
