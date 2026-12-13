package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/km/university-analytics/internal/handlers"
	"github.com/km/university-analytics/internal/recommender"
	"github.com/km/university-analytics/internal/repository"
	"github.com/km/university-analytics/internal/router"
	"github.com/km/university-analytics/pkg/config"
)

func main() {
	cfg := config.Load()

	repo, err := repository.New(cfg)
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer repo.Close()

	// A configured form always uses the private, non-synthetic dataset.
	if cfg.WebhookSecret == "" {
		cfg.Demo, err = repo.OnlySampleSurveys()
		if err != nil {
			log.Fatal("Failed to determine survey source:", err)
		}
	}

	rec := recommender.NewRecommender(repo)
	h := handlers.NewHandler(repo, rec, cfg)

	r := router.NewRouter(h)

	log.Printf("Server starting on port %d", cfg.Port)
	server := &http.Server{Addr: fmt.Sprintf(":%d", cfg.Port), Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Server failed:", err)
	}
}
