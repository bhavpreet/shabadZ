package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/bhav-agarwal/zhabadz/internal/api"
	"github.com/bhav-agarwal/zhabadz/internal/db"
)

func cmdServe(database *db.DB, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", defaultAPIPort, "Port to listen on")
	fs.Parse(args)

	server := api.NewServer(database, defaultDataDir, *port)

	log.Printf("Starting zhabadz API server on port %d", *port)
	log.Printf("Data directory: %s", defaultDataDir)
	log.Printf("Database: %s", defaultDBPath)
	log.Printf("Endpoints:")
	log.Printf("  POST /api/recognize  - Upload audio to identify")
	log.Printf("  GET  /api/shabads    - List all shabads")
	log.Printf("  POST /api/shabads    - Add a new shabad")
	log.Printf("  GET  /api/shabads/:id - Get shabad details")
	log.Printf("  DEL  /api/shabads/:id - Delete a shabad")

	if err := server.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
