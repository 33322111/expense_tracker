package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := getEnv("WEB_HTTP_PORT", "8080")
	authURL := mustURL(getEnv("AUTH_BASE_URL", "http://localhost:8081"))
	expenseURL := mustURL(getEnv("EXPENSE_BASE_URL", "http://localhost:8082"))

	mux := http.NewServeMux()
	mux.Handle("/auth/", proxyWithPrefix(authURL, "/auth"))
	mux.Handle("/expenses/", proxyWithPrefix(expenseURL, "/expenses"))
	mux.Handle("/healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	mux.Handle("/", http.FileServer(http.Dir("web/static")))

	logger.Info("web service started", "port", port)
	if err := http.ListenAndServe(":"+port, requestLog(logger, mux)); err != nil {
		logger.Error("web service stopped", "error", err)
		os.Exit(1)
	}
}

func proxyWithPrefix(target *url.URL, prefix string) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		originalDirector(r)
		r.URL.Path = singleJoiningSlash(target.Path, strings.TrimPrefix(r.URL.Path, prefix))
	}
	return proxy
}

func singleJoiningSlash(a, b string) string {
	switch {
	case strings.HasSuffix(a, "/") && strings.HasPrefix(b, "/"):
		return a + b[1:]
	case !strings.HasSuffix(a, "/") && !strings.HasPrefix(b, "/"):
		return a + "/" + b
	default:
		return a + b
	}
}

func mustURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return parsed
}

func requestLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Info("request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
