package db

import (
	"database/sql"
	"log"
	"time"

	_ "github.com/lib/pq"
)

func Connect(url string) *sql.DB {
	database, err := sql.Open("postgres", url)
	if err != nil {
		log.Fatalf("db: failed to open connection: %v", err)
	}

	database.SetMaxOpenConns(25)
	database.SetMaxIdleConns(5)
	database.SetConnMaxLifetime(5 * time.Minute)

	if err := database.Ping(); err != nil {
		log.Fatalf("db: failed to ping: %v", err)
	}

	log.Println("db: connected")
	return database
}
