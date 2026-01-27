# ☁️ cloud-storage-adapter - 多云存储适配服务

[![Go](https://img.shields.io/badge/Go-1.25.4-blue.svg)](https://golang.org)
[![Gin](https://img.shields.io/badge/Gin-v1.11.0-green.svg)](https://gin-gonic.com)

一个基于 Go 语言和 Gin 框架构建的通用云存储适配服务，支持对接主流云存储厂商，提供统一的文件管理 API 接口。

## 🌟 核心特性

- **多云存储支持**：无缝集成阿里云 OSS、AWS S3、华为云 OBS、腾讯云 COS、Volc Engine TOS 等主流云存储服务
- **统一 API 接口**：标准化的文件上传、下载、删除、列表等 RESTful API
- **灵活的桶类型**：支持 `public`（公开访问）和 `private`（私有访问）两种存储桶类型
- **自动签名处理**：私有桶自动返回临时访问链接（默认有效期 24 小时）
- **配置热加载**：通过 Viper 实现配置动态更新
- **企业级中间件**：集成日志记录、请求追踪、错误处理等企业级功能

## ☁️ 支持的云存储提供商

| 云服务商       | 支持状态 | 配置标识         |
|----------------|----------|------------------|
| 阿里云 OSS     | ✅ 已支持 | `aliyun_oss`     |
| AWS S3         | ✅ 已支持 | `aws_s3`         |
| 华为云 OBS     | ✅ 已支持 | `huawei_obs`     |
| 腾讯云 COS     | ✅ 已支持 | `tencent_cos`    |
| Volc Engine TOS| ✅ 已支持 | `volcane_tos`    |

## 🚀 快速开始

### 1. 安装依赖
```bash
make install
```

### 2. 配置服务
编辑 `config/config.yaml`，配置您的云存储凭证：
```yaml
storage:
  # 默认私有存储配置（必填）
  private:
    provider: "tencent_cos"  # 选择云服务商
    secret_id: "YOUR_SECRET_ID"
    secret_key: "YOUR_SECRET_KEY"
    region: "ap-shanghai"
    bucket: "private-bucket"

  # 公开存储配置（可选）
  public:
    provider: "aliyun_oss"
    access_key: "YOUR_ACCESS_KEY"
    secret_key: "YOUR_SECRET_KEY"
    endpoint: "oss-cn-hangzhou.aliyuncs.com"
    bucket: "public-bucket"
```

### 3. 启动服务
```bash
# 开发模式（热重载）
make dev

# 生产模式
make run
```

## 📡 API 使用示例

### 上传文件
```bash
curl -X POST \n  http://localhost:8090/api/v1/files/upload \n  -F "file=@example.jpg" \n  -F "folder=images" \n  -F "bucket_type=public"
```

响应示例：
```json
{
  "code": 200,
  "message": "success",
  "data": {
    "key": "images/1717123456789.jpg",
    "url": "https://public-bucket.example.com/images/1717123456789.jpg",
    "size": 1048576,
    "filename": "example.jpg",
    "provider": "aliyun_oss",
    "bucket_type": "public",
    "is_public": true
  }
}
```

### 获取存储信息
```bash
curl http://localhost:8090/api/v1/files/info
```

## ⚙️ 配置说明

### 桶类型（BucketType）

所有涉及存储的 API 都支持 `bucket_type` 参数，**必须**为以下值之一：

| 值       | 说明                     |
|----------|--------------------------|
| `public` | 使用公开存储配置（可选） |
| `private`| 使用私有存储配置（默认） |

> **注意**：当未指定 `bucket_type` 时，默认使用 `private` 存储配置

## 🤝 贡献指南

欢迎贡献！请遵循以下步骤：
1. Fork 本仓库
2. 创建新特性分支 (`git checkout -b feature/your-feature`)
3. 提交您的更改 (`git commit -am 'Add some feature'`)
4. 推送到分支 (`git push origin feature/your-feature`)
5. 创建 Pull Request

## 📄 许可证

本项目基于 [Apache 2.0](LICENSE) 许可证发布。