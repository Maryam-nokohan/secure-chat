package main

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	gSession "github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/sessions"
	"github.com/markbates/goth/gothic"

	"github.com/maryam-nokohan/secure-chat/cmd/server/setup"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/http/handlers"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/http/middlewares"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/http/routes"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/http/spa"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/websocket"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/auth"
	emailAdapter "github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/email"
	natsPkg "github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/nats"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/postgres"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/postgres/migrations"
	redisPkg "github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/redis"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/s3storage"
	"github.com/maryam-nokohan/secure-chat/internal/adapters/secondary/turn"
	"github.com/maryam-nokohan/secure-chat/internal/configs"
	adminApp "github.com/maryam-nokohan/secure-chat/internal/core/application/admin"
	callApp "github.com/maryam-nokohan/secure-chat/internal/core/application/call"
	chatApp "github.com/maryam-nokohan/secure-chat/internal/core/application/chat"
	contactApp "github.com/maryam-nokohan/secure-chat/internal/core/application/contact"
	msgApp "github.com/maryam-nokohan/secure-chat/internal/core/application/message"
	userApp "github.com/maryam-nokohan/secure-chat/internal/core/application/user"
	verificationApp "github.com/maryam-nokohan/secure-chat/internal/core/application/verification.go"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

const frontendDist = "./frontend/dist"

func main() {
	pkg.Init()
	pkg.LogInfo("Starting server...")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := configs.Load()
	if err != nil {
		pkg.LogFattal(err.Error())
	}
	db, err := postgres.NewDB(cfg)
	if err != nil {
		pkg.LogFattal(err.Error())
	}
	if err = migrations.RunMigrations(db); err != nil {
		pkg.LogFattal(err.Error())
	}

	chatRepo := postgres.NewChatRepository(db)
	msgRepo := postgres.NewMessageRepository(db)

	rdb := redisPkg.NewRedis(cfg.RedisURL)
	basecache := redisPkg.NewRedisCache(rdb)

	encKey, err := hex.DecodeString(cfg.CacheEncryptionKey)
	if err != nil || len(encKey) != 32 {
		pkg.LogFattal("CACHE_ENCRYPTION_KEY must be a 64-character hex string (32 bytes)")
	}
	cache, err := redisPkg.NewEncryptedCache(basecache, encKey)
	if err != nil {
		pkg.LogFattal(err.Error())
	}

	userRepo, err := postgres.NewUserRepositoryService(db, cache)
	if err != nil {
		pkg.LogFattal(err.Error())
	}

	broker, err := natsPkg.NewNATS(cfg.NatsURL)
	if err != nil {
		pkg.LogFattal("failed to connect to NATS: " + err.Error())
	}

	store := sessions.NewCookieStore([]byte(cfg.JWTSecret))
	store.MaxAge(int(12 * time.Hour / time.Second))
	store.Options.Path = "/"
	store.Options.HttpOnly = true
	store.Options.Secure = false // setup true in product...
	store.Options.SameSite = http.SameSiteLaxMode

	gothic.Store = store
	oauthSvc := auth.NewGothOAuthService(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleCallbackURL)

	jwtSvc := auth.NewJWTService(cfg.JWTSecret)

	var mailer ports.EmailSender
	if cfg.SMTPHost == "" {
		pkg.LogInfo("SMTP_HOST not set: verification codes will be logged (dev only)")
		mailer = emailAdapter.NewConsoleSender()
	} else {
		mailer, err = emailAdapter.NewSMTPSender(emailAdapter.SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom,
		})
		if err != nil {
			pkg.LogFattal(err.Error())
		}
	}
	verificationSvc := verificationApp.NewService(redisPkg.NewVerificationStore(rdb), mailer, userRepo, []byte(cfg.JWTSecret))
	userSvc := userApp.NewUserService(userRepo, jwtSvc, verificationSvc)
	chatSvc := chatApp.NewChatService(chatRepo, msgRepo, cache, broker)
	msgSvc := msgApp.NewMessageService(msgRepo, userRepo, cache)

	contactRepo := postgres.NewContactRepository(db)
	contactSvc := contactApp.NewService(contactRepo, userRepo, chatSvc)

	fileStorage, err := s3storage.New(ctx, s3storage.Config{
		Region:          cfg.S3Region,
		Bucket:          cfg.S3Bucket,
		AccessKeyID:     cfg.S3AccessKeyID,
		SecretAccessKey: cfg.S3SecretAccessKey,
		Endpoint:        cfg.S3Endpoint,
		PublicEndpoint:  cfg.S3PublicEndpoint,
		UsePathStyle:    cfg.S3UsePathStyle,
	})
	if err != nil {
		pkg.LogFattal("failed to initialize S3 storage: " + err.Error())
	}

	attachmentRepo := postgres.NewAttachmentRepository(db)

	// 1:1 voice calls: signaling goes through the WebSocket + NATS, media is
	// peer-to-peer (TURN relays it when a direct path isn't possible).
	// Group calls need a LiveKit token issuer; nil keeps them disabled.
	iceProvider := turn.New(turn.Config{URLs: setup.SplitCSV(cfg.TURNURLs), Secret: cfg.TURNSecret})
	callSvc := callApp.NewService(chatSvc, broker, nil)

	hub := websocket.NewHub()
	go hub.Run()

	pubSub := chatApp.NewPubSubService(broker, hub)
	if err := pubSub.Start(ctx); err != nil {
		pkg.LogFattal("failed to start pubsub: " + err.Error())
	}
	if err := setup.BootstrapAdmin(userRepo); err != nil {
		pkg.LogError(err)
	}

	adminSvc := adminApp.NewService(userRepo, chatRepo, msgRepo, func() int {
		return len(hub.GetOnlineUserIDs())
	})
	attachmentHandler := handlers.NewAttachmentHandler(chatSvc, attachmentRepo, fileStorage)
	settingsHandler := handlers.NewSettingsHandler(userRepo, fileStorage)
	contactHandler := handlers.NewContactHandler(contactSvc)
	authHandler := handlers.NewAuthHandler(userSvc, oauthSvc, verificationSvc)
	wsHandler := websocket.NewHandler(hub, msgSvc, broker, chatSvc, callSvc)
	roomHandler := handlers.NewRoomHandler(chatSvc, msgSvc, hub)
	userHandler := handlers.NewUserHandler(userRepo, verificationSvc)
	adminHandler := handlers.NewAdminHandler(adminSvc, hub)
	callHandler := handlers.NewCallHandler(callSvc, iceProvider)

	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()
	r.SetTrustedProxies(nil)

	gstore := cookie.NewStore([]byte(cfg.CSRFSecrete))
	r.Use(gSession.Sessions("csrf_session", gstore))
	r.Use(middlewares.SecurityHeaders())
	r.Use(middlewares.CSRFMiddleware(cfg.CSRFSecrete))
	r.Use(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/static/") {
			c.Header("Cache-Control", "no-cache")
		}
		c.Next()
	})
	r.Static("/static", "./static")
	r.LoadHTMLGlob("templates/**/*.html")
	routes.SetupRoutes(r, authHandler, wsHandler, roomHandler, userHandler, adminHandler, contactHandler, settingsHandler, jwtSvc, userSvc, attachmentHandler, callHandler)
	spa.Register(r, frontendDist)
	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		pkg.LogInfo("Listening on :8080")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			pkg.LogFattal("server error: " + err.Error())
		}
	}()

	<-ctx.Done()
	stop()
	pkg.LogInfo("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		pkg.LogError(err)
	}

	broker.Close()

	if sqlDB, err := db.DB(); err != nil {
		pkg.LogError(err)
	} else if err := sqlDB.Close(); err != nil {
		pkg.LogError(err)
	}

	if err := rdb.Close(); err != nil {
		pkg.LogError(err)
	}

	pkg.LogInfo("Shutdown complete.")
}