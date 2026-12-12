package main

import (
	"log"
	"net/http"
	"os"

	"github.com/asdspal/scheduler-lab/internal/scheduler"
)

func main() {
	addr := os.Getenv("SCHEDULER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /scheduler/simulate", scheduler.SimulateHandler)
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))

	log.Printf("Scheduler Lab listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
