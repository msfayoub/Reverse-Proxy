// Command testbackend is a small server for trying the proxy: go run ./cmd/testbackend 9001
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	port := "9001"
	if len(os.Args) > 1 {
		port = os.Args[1]
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "backend %s: %s %s\n", port, r.Method, r.URL.Path)
	})
	log.Printf("[backend] listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
