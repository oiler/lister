// Command lister runs the lister service.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
	"lister/internal/mail"
	"lister/internal/oauth"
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

type config struct {
	dev            bool
	addr           string
	baseURL        string
	dbPath         string
	clientIPHeader string
	mailer         auth.Mailer
	canonicalHost  string // empty in dev mode
	logKey         []byte
	logKeyRandom   bool // LISTER_LOG_KEY was unset
	alertEmail     string // LISTER_ALERT_EMAIL: who hears when sign-in emails run low
	siteOrigin     string // LISTER_SITE_ORIGIN: the marketing site, whose form may post to sign-in
}

// loadConfig reads settings from the environment. Outside dev mode it refuses
// to start without a real mail sender and an https base URL, so production
// never writes sign-in codes to a log or sends links that browsers would
// refuse the __Host- cookies on.
func loadConfig(getenv func(string) string) (config, error) {
	get := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	c := config{
		dev:            getenv("LISTER_DEV") == "1",
		addr:           get("LISTER_ADDR", "127.0.0.1:8080"),
		baseURL:        strings.TrimRight(get("LISTER_BASE_URL", "http://localhost:8080"), "/"),
		dbPath:         get("LISTER_DB", "lister.db"),
		clientIPHeader: getenv("LISTER_CLIENT_IP_HEADER"),
	}
	c.logKey = []byte(getenv("LISTER_LOG_KEY"))
	if len(c.logKey) == 0 {
		// Hashes in security events then match only until the next restart.
		c.logKey, c.logKeyRandom = make([]byte, 32), true
		if _, err := rand.Read(c.logKey); err != nil {
			return c, err
		}
	}
	if v := getenv("LISTER_ALERT_EMAIL"); v != "" {
		addr, err := auth.NormalizeEmail(v)
		if err != nil {
			return c, fmt.Errorf("LISTER_ALERT_EMAIL is not a valid email address")
		}
		c.alertEmail = addr
	}
	if v := getenv("LISTER_SITE_ORIGIN"); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && !(c.dev && u.Scheme == "http")) || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			return c, fmt.Errorf("LISTER_SITE_ORIGIN must be an https origin, such as https://uselister.com")
		}
		c.siteOrigin = v
	}
	if c.dev && getenv("FLY_APP_NAME") != "" {
		// Dev mode logs sign-in codes and drops Secure cookies and HSTS.
		return c, fmt.Errorf("LISTER_DEV=1 is refused on Fly.io")
	}
	if c.dev {
		c.mailer = mail.Log{W: os.Stdout}
		return c, nil
	}
	u, err := url.Parse(c.baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return c, fmt.Errorf("LISTER_BASE_URL must be an https origin, such as https://li.uselister.com")
	}
	c.canonicalHost = u.Host
	if getenv("FLY_APP_NAME") != "" && c.clientIPHeader == "" {
		// Behind Fly's proxy, every request would share one per-IP limit.
		return c, fmt.Errorf("set LISTER_CLIENT_IP_HEADER=Fly-Client-IP on Fly.io")
	}
	key, from := getenv("LISTER_RESEND_API_KEY"), getenv("LISTER_MAIL_FROM")
	if key == "" || from == "" {
		return c, fmt.Errorf("set LISTER_RESEND_API_KEY and LISTER_MAIL_FROM, or LISTER_DEV=1 to write emails to the log")
	}
	if strings.ContainsAny(from, "\r\n") {
		return c, fmt.Errorf("LISTER_MAIL_FROM has a newline")
	}
	c.mailer = &mail.Resend{APIKey: key, From: from}
	return c, nil
}

func run(log *slog.Logger) error {
	c, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	if c.logKeyRandom && !c.dev {
		log.Warn("LISTER_LOG_KEY is unset; hashes in security events match only until the next restart")
	}
	db, err := store.Open(c.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := &web.Server{
		Auth:           &auth.Service{DB: db, Mailer: c.mailer, BaseURL: c.baseURL, AlertEmail: c.alertEmail, Log: log},
		Lists:          &lists.Service{DB: db},
		OAuth:          &oauth.Service{DB: db},
		Dev:            c.dev,
		Log:            log,
		ClientIPHeader: c.clientIPHeader,
		Ping:           db.PingContext,
		CanonicalHost:  c.canonicalHost,
		LogKey:         c.logKey,
		SiteOrigin:     c.siteOrigin,
	}
	log.Info("listening", "addr", c.addr, "dev", c.dev, "base", c.baseURL)
	hs := &http.Server{
		Addr:              c.addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Covers a sign-in or invite request that waits on the mail sender,
		// whose client gives up after 8 seconds.
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	// On a deploy or restart, finish requests in flight before closing the
	// database, so a sign-in doesn't send its email and then drop the reply.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	go sweepTrash(ctx, srv.Lists, log)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return hs.Shutdown(shutCtx)
}

// sweepTrash removes items in the trash longer than lists.TrashTTL, at start
// and then hourly. Reads already leave them out, so a late sweep only keeps
// rows longer than promised.
func sweepTrash(ctx context.Context, l *lists.Service, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := l.PurgeTrash(ctx); err != nil && ctx.Err() == nil {
			log.Error("sweep trash", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
