# 基因测序数据分析系统

基于微服务架构的基因测序数据分析平台，支持FASTQ文件上传、序列比对、变异检测和结果可视化。

## 系统架构

```
┌─────────────────┐
│   Frontend      │  React + Ant Design
└────────┬────────┘
         │
┌────────▼────────┐
│   API Gateway   │  Go + gRPC
└────────┬────────┘
         │
   ┌─────┴──────┐
   ▼            ▼
┌───────┐    ┌──────────┐
│ Ingest│    │ Analysis │
│Service│    │ Service  │
└───┬───┘    └─────┬────┘
    │               │
    │   ┌───────┐   │
    └──►│Rabbit │◄──┘
        │ MQ    │
        └───┬───┘
            │
┌───────────▼──────────┐
│     MinIO / Ceph     │  对象存储
└──────────────────────┘
            │
┌───────────▼──────────┐
│      MongoDB         │  任务和结果存储
└──────────────────────┘
```

## 核心功能

### 1. 数据接入服务 (Ingest Service)
- gRPC接口接收FASTQ文件
- 文件分片上传至Ceph/MinIO对象存储
- 创建分析任务并发送至消息队列
- 任务状态管理

### 2. 分析服务 (Analysis Service)
- 从RabbitMQ消费分析任务
- 调用BWA进行序列比对
- 调用GATK进行变异检测
- 统计SNP和Indel数量
- 结果存入MongoDB

### 3. 前端界面
- 任务管理看板
- 实时进度展示
- 结果摘要可视化
- VCF文件下载

## 快速开始

### 使用Docker Compose启动

```bash
cd deploy
docker-compose up -d
```

访问前端界面：http://localhost:3000

### 服务端口

| 服务 | 端口 | 说明 |
|------|------|------|
| 前端 | 3000 | React应用 |
| API网关 | 8080 | REST API |
| Ingest服务 | 50051 | gRPC |
| Analysis服务 | 50052 | gRPC |
| MongoDB | 27017 | 数据库 |
| RabbitMQ | 5672/15672 | 消息队列/管理界面 |
| MinIO | 9000/9001 | 对象存储/控制台 |

## 项目结构

```
.
├── proto/              # gRPC接口定义
├── ingest-service/     # 数据接入服务
│   ├── cmd/           # 主程序入口
│   ├── internal/      # 内部服务
│   └── pkg/           # 公共包 (存储、队列、数据库)
├── analysis-service/   # 分析服务
│   ├── cmd/
│   ├── internal/
│   └── pkg/
├── api-gateway/        # API网关
├── frontend/           # React前端
├── common/             # 公共模型
└── deploy/             # Docker配置
```

## API接口

### 创建任务
```bash
POST /api/tasks
Content-Type: application/json

{
  "sampleName": "sample_001",
  "referenceGenome": "hg38"
}
```

### 上传FASTQ文件
```bash
POST /api/tasks/{taskId}/upload
Content-Type: multipart/form-data
```

### 获取任务列表
```bash
GET /api/tasks?page=1&pageSize=10
```

### 获取任务详情
```bash
GET /api/tasks/{taskId}
```

### 下载VCF结果
```bash
GET /api/tasks/{taskId}/download
```

## 任务状态

| 状态 | 说明 |
|------|------|
| PENDING | 待处理 |
| UPLOADING | 上传中 |
| QUEUED | 排队中 |
| ALIGNING | 序列比对中 |
| VARIANT_CALLING | 变异检测中 |
| COMPLETED | 已完成 |
| FAILED | 失败 |

## 技术栈

### 后端
- Go 1.21
- gRPC
- RabbitMQ
- MongoDB
- MinIO / Ceph

### 前端
- React 18
- Ant Design 5
- Axios
- React Router

## 开发说明

### 生成gRPC代码
```bash
cd proto
protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    sequencing.proto
```

### 本地开发
1. 启动MongoDB、RabbitMQ、MinIO
2. 启动ingest-service
3. 启动analysis-service
4. 启动api-gateway
5. 启动前端

## 许可证

MIT
