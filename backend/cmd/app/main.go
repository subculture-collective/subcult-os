package main

import (
	"context"
	"log"

	"git.subcult.tv/PatrickFanella/subcult-os/internal/app"
)

func main() {
	ctx := context.Background()
	config := app.LoadConfig()
	if err := config.Validate(); err != nil {
		log.Fatal(err)
	}
	db, err := app.OpenDB(ctx, config.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	if db != nil {
		defer db.Close()
	}
	if err := app.RunMigrations(ctx, db); err != nil {
		log.Fatal(err)
	}

	server := app.New(config, db)
	go server.RunCheckoutSettlement(ctx)
	log.Printf("subcult-os api listening on %s", config.Addr)
	log.Fatal(app.NewHTTPServer(config.Addr, server.Handler()).ListenAndServe())
}
