package app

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

	"mini-tiktok/config"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/database"
	espkg "mini-tiktok/internal/pkg/elasticsearch"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	redispkg "mini-tiktok/internal/pkg/redis"
	"mini-tiktok/internal/pkg/storage"
	"mini-tiktok/internal/repository"
	"mini-tiktok/internal/search"
	"mini-tiktok/internal/service"
	"mini-tiktok/internal/web"
	"mini-tiktok/internal/worker"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// App 进程内组装好的运行时：HTTP + Kafka worker + 需关闭的依赖。
// App 存的是生命周期所有者。
type App struct {
	srv              *http.Server
	db               *gorm.DB
	rdb              *redis.Client
	producer         *kafkapkg.Producer
	worker           *worker.InteractionConsumer
	searchSyncWorker *worker.SearchSyncConsumer
}

// Run 组装依赖、启动 HTTP 与消费者，阻塞至收到 SIGINT/SIGTERM 后优雅退出。
func Run() error {
	bootCtx := context.Background()
	cfg := config.Conf

	db, err := database.InitMySQL(cfg.Mysql.DSN())
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}

	rdb, err := redispkg.InitRedis(bootCtx, cfg.Redis)
	if err != nil {
		_ = database.Close(db)
		return fmt.Errorf("init redis: %w", err)
	}

	producer := kafkapkg.NewProducer(cfg.Kafka.Brokers)

	store, err := storage.NewMinIOStorage(bootCtx, cfg.Minio)
	if err != nil {
		_ = database.Close(db)
		_ = redispkg.Close(rdb)
		_ = producer.Close()
		return fmt.Errorf("init object storage: %w", err)
	}

	esClient, err := espkg.Init(bootCtx, cfg.Elasticsearch)
	if err != nil {
		_ = database.Close(db)
		_ = redispkg.Close(rdb)
		_ = producer.Close()
		return fmt.Errorf("init elasticsearch: %w", err)
	}

	userRepo := repository.NewUserRepository(db)
	videoRepo := repository.NewVideoRepository(db)
	favRepo := repository.NewFavoriteRepository(db)
	followRepo := repository.NewRelationRepository(db)
	commentRepo := repository.NewCommentRepository(db)
	searchIdx := search.NewIndexer(esClient)

	// 1. 静态资料旁路缓存 + 互动主存储 + 登录会话
	authSession := cache.NewAuthSession(rdb)
	userCache := cache.NewUserCache(rdb, userRepo.GetByIDs)
	videoCache := cache.NewVideoCache(rdb, videoRepo.GetVideosByIDs)
	interact := cache.NewInteractionCache(rdb, cache.NewInteractionWarmLoader(
		favRepo.ListLikedUserIDsByVideoID,
		videoRepo.GetVideoByID,
	))

	// ES：建索引；用户索引为空时从 MySQL 灌存量（只冷启动一次）
	if err := search.Bootstrap(bootCtx, searchIdx, userRepo, videoRepo); err != nil {
		_ = database.Close(db)
		_ = redispkg.Close(rdb)
		_ = producer.Close()
		return fmt.Errorf("bootstrap elasticsearch: %w", err)
	}

	// 热度榜为空时从 MySQL 灌入；已有数据不重写
	if err := interact.BootstrapHotRank(bootCtx, videoRepo.ListAfterID); err != nil {
		_ = database.Close(db)
		_ = redispkg.Close(rdb)
		_ = producer.Close()
		return fmt.Errorf("bootstrap hot rank: %w", err)
	}

	topic := cfg.Kafka.InteractionTopic
	searchSyncTopic := cfg.Kafka.SearchSyncTopic

	// 2. 装配业务 Service / Handler / 路由
	userSvc := service.NewUserService(
		userRepo, followRepo, userCache, authSession, store,
		producer, searchSyncTopic, cfg.JWT.Secret, cfg.JWT.TTL,
	)
	videoSvc := service.NewVideoService(
		store, videoRepo, favRepo, followRepo, userCache, videoCache, interact,
		producer, searchSyncTopic,
	)
	favSvc := service.NewFavoriteService(favRepo, followRepo, userCache, videoCache, interact, producer, topic)
	followSvc := service.NewRelationService(followRepo, userRepo, userCache)
	commentSvc := service.NewCommentService(commentRepo, userCache, videoCache, interact)
	searchSvc := service.NewSearchService(searchIdx, userCache, videoCache, interact, followRepo)

	r := gin.Default()
	r.GET("/health", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{"code": 0, "msg": "ok"})
	})
	web.InitRouter(
		r,
		middleware.AuthOptional(cfg.JWT.Secret, authSession),
		middleware.AuthRequired(cfg.JWT.Secret, authSession),
		web.NewUserHandler(userSvc),
		web.NewVideoHandler(videoSvc),
		web.NewFavoriteHandler(favSvc),
		web.NewRelationHandler(followSvc),
		web.NewCommentHandler(commentSvc),
		web.NewSearchHandler(searchSvc),
	)

	// 3. 启动 Kafka 消费者（独立 goroutine，随 workerCancel 退出）
	workerCtx, workerCancel := context.WithCancel(context.Background())
	kafkaReader := kafkapkg.NewConsumer(cfg.Kafka.Brokers, topic, cfg.Kafka.GroupID)
	interactionWorker := worker.NewInteractionConsumer(kafkaReader, favRepo, interact)
	go interactionWorker.Run(workerCtx)

	searchSyncReader := kafkapkg.NewConsumer(
		cfg.Kafka.Brokers,
		searchSyncTopic,
		cfg.Kafka.SearchSyncGroupID,
	)
	searchSyncWorker := worker.NewSearchSyncConsumer(searchSyncReader, searchIdx, interact)
	go searchSyncWorker.Run(workerCtx)

	a := &App{
		srv: &http.Server{
			Addr:    ":" + cfg.Server.Port,
			Handler: r,
		},
		db:               db,
		rdb:              rdb,
		producer:         producer,
		worker:           interactionWorker,
		searchSyncWorker: searchSyncWorker,
	}

	go func() {
		log.Printf("Server listening on :%s", cfg.Server.Port)
		if err := a.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Listen error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	workerCancel()
	return a.shutdown()
}

// shutdown 按依赖逆序关闭 HTTP、Kafka 消费、Producer、Redis、MySQL。
func (a *App) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := a.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}

	// Kafka Close 可能阻塞；后台关，最多等 2s
	done := make(chan struct{})
	go func() {
		_ = a.worker.Close()
		_ = a.searchSyncWorker.Close()
		_ = a.producer.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		log.Printf("kafka close timeout, continue shutdown")
	}

	if err := redispkg.Close(a.rdb); err != nil {
		log.Printf("redis close: %v", err)
	}
	if err := database.Close(a.db); err != nil {
		log.Printf("mysql close: %v", err)
	}
	log.Println("Server exited")
	return nil
}
