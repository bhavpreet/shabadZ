package main

import (
	"fmt"
	"log"
	"os"

	"github.com/bhav-agarwal/zhabadz/internal/db"
)

const defaultDBPath = "zhabadz.db"
const defaultDataDir = "audio_data"
const defaultAPIPort = 8080

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	database, err := db.Open(defaultDBPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer database.Close()

	if err := database.CreateTables(); err != nil {
		log.Fatalf("create tables: %v", err)
	}

	if err := os.MkdirAll(defaultDataDir, 0755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	switch command {
	case "add":
		cmdAdd(database, args)
	case "recognize":
		cmdRecognize(database, args)
	case "list":
		cmdList(database)
	case "serve":
		cmdServe(database, args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Usage: zhabadz <command> [arguments]

Commands:
  add <audio-file> --title <title> [--raag <raag>] [--writer <writer>]
    Add a shabad to the library
  recognize <audio-file>
    Identify a recording
  list
    List all shabads in the library
  serve [--port <port>]
    Start the API server
`)
}
