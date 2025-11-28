gin-server/
├── cmd/                  # 程序入口
│   └── server/
│       └── main.go       # 启动文件（初始化服务）
├── config/               # 配置管理
│   ├── config.go         # 配置加载逻辑
│   └── config.yaml       # 环境配置文件
├── internal/             # 核心业务代码（禁止外部导入）
│   ├── app/              # 应用层
│   │   └── server.go     # 服务生命周期管理
│   ├── delivery/         # 交付层（HTTP/gRPC等）
│   │   └── http/         # HTTP 交付实现
│   │       ├── router/   # 路由注册
│   │       │   └── routes.go
│   │       ├── middleware/ # Gin中间件
│   │       │   ├── auth.go
│   │       │   └── logger.go
│   │       └── handler/  # HTTP处理器
│   │           ├── user_handler.go
│   │           └── product_handler.go
│   ├── domain/           # 领域层（核心业务）
│   │   ├── model/        # 领域模型
│   │   │   ├── user.go
│   │   │   └── product.go
│   │   └── repository/   # 仓储接口
│   │       ├── user_repo.go
│   │       └── product_repo.go
│   └── infrastructure/   # 基础设施层
│       ├── database/     # 数据库实现
│       │   ├── gorm/     # GORM实现
│       │   │   ├── user_repo_impl.go
│       │   │   └── db_init.go
│       │   └── redis/    # Redis实现
│       ├── cache/        # 缓存逻辑
│       └── logger/       # 日志封装
├── pkg/                  # 可复用的公共包（可被外部项目导入）
│   ├── errorx/           # 统一错误处理
│   └── utils/            # 通用工具
├── migrations/           # 数据库迁移脚本（使用golang-migrate等工具）
├── scripts/              # 运维脚本
├── .env                  # 环境变量
├── go.mod
└── Makefile              # 常用命令封装
