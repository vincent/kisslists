package main

import (
	"database/sql"
	"embed"
	"flag"
	"fmt"
	"html/template"
	"log"
	"os"
	"strings"

	"github.com/vincent/kisslists/pkg"
)

//go:embed static
var staticFiles embed.FS

var (
	dbfile = flag.String("database", "/tmp/kisslists.sqlite", "SQLite database file")
	addr   = flag.String("port", ":80", "HTTP service address")
)

func main() {
	flag.Parse()

	// Test if the database is writable
	if touch(*dbfile) != nil {
		panic(fmt.Errorf("%v is not usable", *dbfile))
	}

	// Open database file
	db, err := sql.Open("sqlite3", *dbfile)
	if err != nil {
		panic(err)
	}

	// Load HTML template from embedded assets
	htmlBytes, err := staticFiles.ReadFile("static/frontend.html")
	if err != nil {
		log.Fatalf("failed to read embedded frontend.html: %v", err)
	}

	// Let the template inline other static assets with {{include}}
	// Template calls use leading slash e.g. {{include "/frontend.css"}} — strip it.
	funcMap := template.FuncMap{
		"include": func(name string) template.HTML {
			name = strings.TrimPrefix(name, "/")
			b, err := staticFiles.ReadFile("static/" + name)
			if err != nil {
				log.Printf("include: %v not found: %v", name, err)
				return ""
			}
			return template.HTML(b) //nolint:gosec // intentional: inlining trusted static assets
		},
	}
	homeTpl := template.Must(template.New("").Funcs(funcMap).Parse(string(htmlBytes)))

	// Initialise database, create it if needed
	store := pkg.NewStore(db)
	if err := store.Bootstrap(); err != nil {
		log.Fatalf("failed to bootstrap database: %v", err)
	}

	// Server frontend & websockets
	server := pkg.NewServer(&store, homeTpl)
	if err := server.Listen(addr); err != nil {
		log.Fatal(err)
	}
}

// touch as in unix
func touch(name string) error {
	file, err := os.OpenFile(name, os.O_RDONLY|os.O_CREATE, 0644)
	if err != nil {
		return err
	}
	return file.Close()
}
