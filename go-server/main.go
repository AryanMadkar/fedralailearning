package main

import (
	"log"
	"strings"

	"deflearn/config"
	"deflearn/db"
	"deflearn/handlers"
	"deflearn/middleware"
	"deflearn/models"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Load .env file if present (ignored in production where env vars are set directly)
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, reading env vars from environment")
	}

	// ── Load config from environment ──────────────────────────────────────────
	cfg := config.Load()
	gin.SetMode(cfg.GinMode)

	// ── Connect to MongoDB ────────────────────────────────────────────────────
	mongoClient := db.Connect(cfg.MongoURI)
	defer db.Disconnect(mongoClient)

	database := mongoClient.Database(cfg.DBName)
	db.EnsureIndexes(database)

	// ── Build handler with all dependencies ───────────────────────────────────
	h := handlers.New(database, cfg)

	// ── Setup Gin router ──────────────────────────────────────────────────────
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.SecurityHeaders())
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		log.Fatalf("invalid TRUSTED_PROXIES config: %v", err)
	}

	// Serve the frontend
	r.StaticFile("/", "./frontend/index.html")
	r.Static("/assets", "./frontend/assets")

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "fedlearn-go-server"})
	})

	// SPA fallback: keep API 404s as JSON while serving frontend for client routes.
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(404, gin.H{"error": "Not found"})
			return
		}
		c.File("./frontend/index.html")
	})

	v1 := r.Group("/api/v1")

	// ── Public routes (no auth) ───────────────────────────────────────────────
	auth := v1.Group("/auth")
	{
		auth.POST("/register", h.Register)
		auth.POST("/login", h.Login)
	}

	// ── Protected routes (JWT required) ──────────────────────────────────────
	protected := v1.Group("")
	protected.Use(middleware.JWTAuth(cfg.JWTSecret))
	{
		// -- Auth refresh (re-issues JWT with current team_id from DB) ----------
		protected.GET("/auth/me", h.GetMe)

		// -- User routes ------------------------------------------------------
		protected.GET("/users/:id", h.GetUserByID)

		// ── Team management [leader only] ─────────────────────────────────────
		teams := protected.Group("/teams")
		{
			teams.POST("", middleware.RequireRole(models.RoleLeader), h.CreateTeam)
			teams.GET("/my", h.GetMyTeam)
			teams.POST("/members", middleware.RequireRole(models.RoleLeader), h.AddMember)
			teams.DELETE("/members/:memberId", middleware.RequireRole(models.RoleLeader), h.RemoveMember)
		}

		// ── Model management ──────────────────────────────────────────────────
		modelRoutes := protected.Group("/models")
		{
			// Leader-only: upload model and configure hyperparameters
			modelRoutes.POST("/upload", middleware.RequireRole(models.RoleLeader), h.UploadModel)
			modelRoutes.PUT("/parameters", middleware.RequireRole(models.RoleLeader), h.SetParameters)

			// Any team member: view the current model
			modelRoutes.GET("/current", h.GetCurrentModel)
		}

		// ── Training ──────────────────────────────────────────────────────────
		training := protected.Group("/training")
		{
			// Only members can submit training data
			training.POST("/start", middleware.RequireRole(models.RoleMember), h.StartTraining)

			// Any team member can check status / history
			// NOTE: /history must be registered BEFORE /:runId to avoid the
			// literal word "history" being interpreted as a run ID param.
			training.GET("/history", h.GetTrainingHistory)
			training.GET("/:runId", h.GetTrainingStatus)
		}
	}

	log.Printf("🚀 Go server listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
