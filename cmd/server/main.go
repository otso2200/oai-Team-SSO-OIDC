package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"openaitemsssooidc/internal/app"
	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/middleware"
)

type healthResponse struct {
	Status string `json:"status"`
}

func main() {
	runtimeConfig, err := config.LoadRuntimeFromEnv()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}
	oidcApp, err := app.NewFromRuntime(runtimeConfig)
	if err != nil {
		log.Fatalf("app initialization error: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", homeHandler)
	mux.HandleFunc("GET /healthz", healthHandler)
	oidcApp.Register(mux)

	server := &http.Server{
		Addr:              ":" + runtimeConfig.Port,
		Handler:           middleware.Logging(mux, log.Default()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("server listening on %s with %d configured OIDC tenant(s)", server.Addr, len(runtimeConfig.Tenants))
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server failed: %v", err)
	}
}

const homeHTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Home</title>
  <style>
    body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f8fafc;color:#0f172a}
    main{width:min(520px,calc(100% - 32px));padding:48px 32px;text-align:center;background:#fff;border:1px solid #e2e8f0;border-radius:24px;box-shadow:0 20px 50px rgba(15,23,42,.08)}
    h1{margin:0 0 12px;font-size:40px;line-height:1.1}
    p{margin:0;color:#64748b;font-size:17px}
  </style>
</head>
<body>
  <main>
    <h1>Hello</h1>
    <p>欢迎回来，祝你今天顺利。</p>
  </main>
</body>
</html>`

func homeHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(homeHTML))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(healthResponse{Status: "ok"}); err != nil {
		log.Printf("failed to write health response: %v", err)
	}
}
