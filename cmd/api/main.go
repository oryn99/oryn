package main

import (
	"log"
	"net/http"

	"oryn/internal/config"
	"oryn/internal/db"
	orynhttp "oryn/internal/http"
)

func main() {
	cfg := config.Load()

	database := db.Connect(cfg.DatabaseURL)
	defer database.Close()

	router := orynhttp.NewRouter(database, cfg)

	log.Printf("oryn: listening on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, router))
}
