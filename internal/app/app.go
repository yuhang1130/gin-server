package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/yuhang1130/gin-server/internal/middleware"
	"github.com/yuhang1130/gin-server/internal/pkg/response"
)

type Application struct {
	Server *http.Server
	AppCtx *AppContext
}

func NewApplication() (*Application, error) {
	// 初始化应用上下文
	if err := InitApp(); err != nil {
		return nil, err
	}

	appCtx := GetAppContext()

	// 初始化Gin引擎
	engine := setupGinEngine(appCtx)

	// 注册路由
	registerRoutes(engine, appCtx)

	server := &http.Server{
		Addr:         ":" + appCtx.Config.Server.Port,
		Handler:      engine,
		ReadTimeout:  60 * time.Second,  // 读取请求超时（包括请求体）
		WriteTimeout: 120 * time.Second, // 写入响应超时（对于大文件上传，需要足够的时间）
		IdleTimeout:  120 * time.Second, // 空闲连接超时
	}

	return &Application{
		Server: server,
		AppCtx: appCtx,
	}, nil
}

func (a *Application) Run() error {
	// 启动服务器
	go func() {
		log.Printf("Server is running on port %s", a.AppCtx.Config.Server.Port)
		if err := a.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %s\n", err)
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	// 设置超时时间，优雅关闭
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := a.Server.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}

	// 关闭资源（使用 AppContext 的 Close 方法）
	if err := Close(); err != nil {
		log.Println("Error closing resources:", err)
	}

	log.Println("Server exiting")
	return nil
}

func setupGinEngine(appCtx *AppContext) *gin.Engine {
	isProd := appCtx.Config.Server.Mode == "production"
	if isProd {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// 文件上传的内存阈值10MB 内存缓冲，超量写临时文件
	engine.MaxMultipartMemory = appCtx.Config.Server.MaxMultipartMemory

	/**
		注册pprof后，可以通过以下HTTP端点访问性能数据：
		- /debug/pprof/ - 性能分析首页
		- /debug/pprof/profile - CPU性能分析
		- /debug/pprof/heap - 堆内存分析
		- /debug/pprof/goroutine - Goroutine信息
		- /debug/pprof/block - 阻塞分析
		- /debug/pprof/threadcreate - 线程创建分析
	**/
	if !isProd {
		pprof.Register(engine)
	}

	// 全局中间件
	engine.Use(
		middleware.RequestIDMiddleware(),
		middleware.BodySizeLimitMiddleware(appCtx.Config.Server.MaxBodySize),
		middleware.LoggingMiddleware(appCtx.GetZapLogger()),
		middleware.RecoveryMiddleware(appCtx.GetZapLogger()),
		middleware.CORSMiddleware(appCtx.Config.Server.CorsAllowed),
	)

	// 获取验证器实例并注册自定义验证
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		// 使用 JSON tag 作为字段名（而不是结构体字段名）
		v.RegisterTagNameFunc(func(fld reflect.StructField) string {
			field := fld.Tag.Get("json")
			if field == "" {
				field = fld.Tag.Get("form")
			}
			name := strings.SplitN(field, ",", 2)[0]
			fmt.Println("name", name)
			if name == "-" {
				return ""
			}
			return name
		})
	}

	return engine
}

func registerRoutes(r *gin.Engine, appCtx *AppContext) {
	r.NoRoute(func(c *gin.Context) {
		// 对于其他未找到的路由，继续默认处理
		response.NotFoundFunc(c, "Not Found")
	})

	// 健康检查处理函数
	healthCheck := func(c *gin.Context) {
		response.SuccessFunc(c, gin.H{
			"status":  "ok",
			"message": "success",
			"time":    time.Now().Format("2006-01-02 15:04:05"),
		})
	}

	// Kubernetes 健康检查端点
	r.GET("/ready", healthCheck) // Readiness Probe
	r.GET("/live", healthCheck)  // Liveness Probe

	// API版本路由
	api := r.Group("/api")
	{
		// 文件管理路由（公开访问）- 使用单例 Handler
		fileHandler := appCtx.GetFileHandler()
		fileGroup := api.Group("/files")
		{
			fileGroup.POST("/upload", fileHandler.UploadFile)    // 上传文件
			fileGroup.GET("/download", fileHandler.DownloadFile) // 下载文件
			fileGroup.DELETE("/delete", fileHandler.DeleteFile)  // 删除文件
			fileGroup.GET("/url", fileHandler.GetFileURL)        // 获取文件URL
			fileGroup.GET("/list", fileHandler.ListFiles)        // 列出文件
			fileGroup.GET("/info", fileHandler.GetStorageInfo)   // 获取存储信息
		}
	}
}
