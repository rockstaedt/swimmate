package main

import (
	"context"
	"database/sql"
	"flag"
	"github.com/alexedwards/scs/postgresstore"
	"github.com/alexedwards/scs/v2"
	"github.com/rockstaedt/swimmate/internal/models"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
)

var version string

type application struct {
	logger         *slog.Logger
	swims          models.SwimModel
	users          models.UserModel
	templateCache  map[string]*template.Template
	version        string
	sessionManager *scs.SessionManager
	loginLimiter   *loginLimiter
}

func main() {
	secureCookie := flag.Bool("secure-cookie", true, "only send the session cookie over HTTPS")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	templateCache, err := newTemplateCache()
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}

	db, err := openDB()
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("error closing database", "error", err)
		}
	}()

	logger.Info("database connection pool established")

	app := &application{
		logger:        logger,
		templateCache: templateCache,
		version:       version,
		swims:         models.NewSwimModel(db),
		users:         models.NewUserModel(db),
		loginLimiter:  newLoginLimiter(maxFailedLogins, failedLoginsWindow),
	}

	sessionManager := scs.New()
	sessionManager.Store = postgresstore.New(db)
	sessionManager.Lifetime = 12 * time.Hour
	sessionManager.Cookie.Secure = *secureCookie
	sessionManager.Cookie.SameSite = http.SameSiteLaxMode

	app.sessionManager = sessionManager

	port := ":8998"
	srv := &http.Server{
		Addr:         port,
		Handler:      app.routes(),
		ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelError),
		IdleTimeout:  time.Minute,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	logger.Info("starting server", "port", port)

	err = srv.ListenAndServe()
	logger.Error(err.Error())
	os.Exit(1)
}

func openDB() (*sql.DB, error) {
	db, err := sql.Open("postgres", os.Getenv("DB_DSN"))
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = db.PingContext(ctx)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	// Return the sql.DB connection pool.
	return db, nil
}
