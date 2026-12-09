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

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "bank_http_requests_total",
			Help: "Total number of HTTP requests processed",
		},
		[]string{"code", "method"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "bank_http_request_duration_seconds",
			Help:    "Duration of HTTP requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method"},
	)
)

var (
	rdb *redis.Client
	ctx = context.Background()
)

func initRedis() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}

	rdb = redis.NewClient(&redis.Options{
		Addr: addr,
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Println("REQUEST:", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
		log.Println("REQUEST COMPLETED IN:", time.Since(start))
	})
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Println("PANIC RECOVERED:", err)
				http.Error(w, "INTERNAL SERVER ERROR", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func instrument(handler http.HandlerFunc) http.Handler {
	duration := promhttp.InstrumentHandlerDuration(
		httpRequestDuration, handler,
	)
	counter := promhttp.InstrumentHandlerCounter(
		httpRequestsTotal, duration,
	)
	return counter
}
func health(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "BANK API RUNNING")

	_, err := rdb.Incr(ctx, "health:requests").Result()
	if err != nil {
		log.Println("REDIS ERROR:", err)
	}
}
func account(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ACC API ENDPOINT")

	_, err := rdb.Incr(ctx, "account:requests").Result()
	if err != nil {
		log.Println("REDIS ERROR:", err)
	}
}
func transactions(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "USER TRANSACTION ENDPOINT")
	_, err := rdb.Incr(ctx, "transactions:requests").Result()
	if err != nil {
		log.Println("REDIS ERROR:", err)
	}
}
func adminTransactions(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ADMIN TRANSACTION ENDPOINT")
}
func adminPOST(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ADMIN POST ENDPOINT")
}
func adminGET(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "ADMIN GET ENDPOINT")
}
func main() {
	initRedis()
	defer rdb.Close()
	publicMux := http.NewServeMux()
	publicMux.Handle("GET /healthz", instrument(health))
	publicMux.Handle("GET /account", instrument(account))
	publicMux.Handle("GET /transactions", instrument(transactions))
	publicMux.Handle("GET /metrics", promhttp.Handler())
	privateMux := http.NewServeMux()
	privateMux.HandleFunc("POST /admin", adminPOST)
	privateMux.HandleFunc("GET /admin", adminGET)
	privateMux.HandleFunc("GET /admin/transactions", adminTransactions)
	serverPublic := &http.Server{
		Addr:    ":9000",
		Handler: recoveryMiddleware(loggingMiddleware(publicMux)),
	}
	serverPrivate := &http.Server{
		Addr:    "127.0.0.1:9090",
		Handler: recoveryMiddleware(loggingMiddleware(privateMux)),
	}
	serverErrors := make(chan error, 2)
	go func() {
		fmt.Println("PUBLIC SERVER RUNNING AT 9000")
		err := serverPublic.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("PUBLIC SERVER: %w", err)
		}
	}()
	go func() {
		fmt.Println("PRIVATE SERVER RUNNING AT 9090")
		err := serverPrivate.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("PRIVATE SERVER: %w", err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)
	select {
	case sig := <-stop:
		fmt.Println("RECEIVED SIGNAL:", sig)
	case err := <-serverErrors:
		log.Println("SERVER FAILED:", err)
	}
	fmt.Println("SHUTTING DOWN SERVERS...")
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()
	errPublic := serverPublic.Shutdown(shutdownCtx)
	errPrivate := serverPrivate.Shutdown(shutdownCtx)
	if errPublic != nil {
		log.Println("Public shutdown error:", errPublic)
	}
	if errPrivate != nil {
		log.Println("Private shutdown error:", errPrivate)
	}
	fmt.Println("SERVERS STOPPED")
}
