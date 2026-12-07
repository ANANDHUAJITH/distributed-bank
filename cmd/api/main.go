
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)
func loggingMiddleware(next http.Handler) http.Handler{
	return http.HandleFunc(w http.ResponseWriter, r *http.Request){
		start:=time.Now()
		log.Println("REQUEST:",r.Method, r.URL.path)
		next.ServeHTTP(w, r)
		log.Println(
			"REQUEST cOMPLETED IN :",
			time.Since(start)
		)
	}
}
func recoveryMiddleware(next http.Handler) http.Handler{
	return http.HandleFunc(w http.ResponseWriter, r *http.Request){
		defer func(){
			if err:= recover(): err != nil{
				log.Println("PANIC RECOVERED:",err)
				http.Error(
					w,"INTERBNAL SEVER ERROR")
				)
			}
		}()
		next.ServeHTTP(w, r)
	}
}
func health(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "BANK API RUNNING")
}
func account(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ACCOUNTS ENDPOINT")
}
func transactions(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "TRANSACTIONS ENDPOINT")
}
func adminGet(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ADMIN GET ENDPOINT")
}
func adminPost(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ADMIN POST ENDPOINT")
}
func main() {
	// PUBLIC ROUTER
	publicMux := http.NewServeMux()
	publicMux.HandleFunc("GET /healthz", health)
	publicMux.HandleFunc("GET /accounts", account)
	publicMux.HandleFunc("GET /transactions", transactions)
	// PRIVATE ROUTER
	privateMux := http.NewServeMux()
	privateMux.HandleFunc("GET /admin", adminGet)
	privateMux.HandleFunc("POST /admin", adminPost)
	// PUBLIC SERVER
	serverPublic := &http.Server{
		Addr:         ":9000",
		Handler:     recoveryMiddleware(loggingMiddleware(publicMux)),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	// PRIVATE SERVER
	serverPrivate := &http.Server{
		Addr:         "127.0.0.1:9090",
		Handler:      recoveryMiddleware(loggingMiddleware(privateMux)),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	// SERVER ERROR CHANNEL
	serverErrors := make(chan error, 2)
	// START PUBLIC SERVER
	go func() {
		fmt.Println("BANK PUBLIC API ON :9000")
		err := serverPublic.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("public server: %w", err)
		}
	}()
	// START PRIVATE SERVER
	go func() {
		fmt.Println("BANK PRIVATE API ON :9090")
		err := serverPrivate.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("private server: %w", err)
		}
	}()
	// WAIT FOR INTERRUPT OR SERVER ERROR
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)
	select {
	case sig := <-stop:
		fmt.Println("Received signal:", sig)
	case err := <-serverErrors:
		log.Println("Server failed:", err)
	}
	fmt.Println("Shutting down servers...")
	// GRACEFUL SHUTDOWN
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()
	errPublic := serverPublic.Shutdown(ctx)
	errPrivate := serverPrivate.Shutdown(ctx)
	if errPublic != nil {
		log.Println("Public shutdown error:", errPublic)
	}
	if errPrivate != nil {
		log.Println("Private shutdown error:", errPrivate)
	}
	fmt.Println("Servers stopped")
}
