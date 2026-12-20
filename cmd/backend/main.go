package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	port := flag.Int("port", 8081, "Backend Server Port")
	flag.Parse()

	address := fmt.Sprintf("127.0.0.1:%d", *port)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		log.Printf(
			"[Backend %d] Method=%s Path=%s RemoteAddr=%s",
			*port,
			r.Method,
			r.URL.Path,
			r.RemoteAddr,
		)
		//error handling
		_, err := fmt.Fprintf(w, "Response from Backend %d\n", *port)
		if err != nil {
			log.Printf("Failed to write response: %v", err)
		}
	})
	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	log.Printf("Backend server started and lisening on %s", address)
	//error handling
	err := server.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		log.Fatalf("Backend server failed: %v", err)
	}
}
