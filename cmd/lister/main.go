// Command lister runs the lister service.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
	"lister/internal/store"
	"lister/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("lister stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	dev := os.Getenv("LISTER_DEV") == "1"
	addr := env("LISTER_ADDR", "127.0.0.1:8080")
	baseURL := strings.TrimRight(env("LISTER_BASE_URL", "http://localhost:8080"), "/")

	if !dev {
		// No real mail provider until M6. Failing here beats silently
		// writing sign-in codes to a production log.
		return fmt.Errorf("no mail provider configured; set LISTER_DEV=1 to write emails to the log")
	}

	db, err := store.Open(env("LISTER_DB", "lister.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	srv := &web.Server{
		Auth:  &auth.Service{DB: db, Mailer: logMailer{os.Stdout}, BaseURL: baseURL},
		Lists: &lists.Service{DB: db},
		Dev:   dev,
		Log:   log,
	}
	log.Info("listening", "addr", addr, "dev", dev)
	hs := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	return hs.ListenAndServe()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// logMailer writes emails to w instead of sending them. Dev mode only.
type logMailer struct{ w io.Writer }

func (m logMailer) Send(_ context.Context, to, subject, body string) error {
	_, err := fmt.Fprintf(m.w, "\n--- email to %s: %s ---\n%s---\n", to, subject, body)
	return err
}
