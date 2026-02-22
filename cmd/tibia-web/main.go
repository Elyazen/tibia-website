package main

import (
	"log"
	"net/http"
	"tibia-web/internal/app"
	"tibia-web/internal/config"
	"tibia-web/internal/utils"
)

func main() {
	log.Println("Tibia Web Server v0.3 (Modernized)")

	cfg := config.DefaultConfig()
	if !cfg.Load("config.cfg") {
		log.Println("WARN: Could not load config.cfg, using defaults")
	}

	application, err := app.NewApp(cfg)
	if err != nil {
		log.Fatalf("ERR: Failed to initialize application: %v", err)
	}

	router := application.Router()

	if utils.FileExists(cfg.HttpsCertFile) && utils.FileExists(cfg.HttpsKeyFile) {
		log.Printf("INFO: Running over HTTPS on port %v", cfg.HttpsPort)
		log.Fatal(http.ListenAndServeTLS(utils.JoinHostPort("", cfg.HttpsPort), cfg.HttpsCertFile, cfg.HttpsKeyFile, router))
	} else {
		log.Printf("WARN: Running over HTTP on port %v (NOT SECURE)", cfg.HttpPort)
		log.Fatal(http.ListenAndServe(utils.JoinHostPort("", cfg.HttpPort), router))
	}
}
