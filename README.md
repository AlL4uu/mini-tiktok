# mini-tiktok

短视频平台 MVP：用户可刷 Feed、投稿、点赞、评论、关注与搜索。前后端分离，接口统一为 `/api/v1`。

## 技术栈

| 层 | 技术 |
|---|---|
| 前端 | React 19 · TypeScript · Vite · React Router · Swiper |
| 后端 | Go · Gin · GORM · JWT |
| 存储 | MySQL 8 · Redis 7 · MinIO · Elasticsearch 8（IK） |
| 消息 | Kafka（点赞异步落库；用户/视频搜索索引同步） |
| 基建 | Docker Compose（MySQL / Redis / MinIO / Kafka / ES） |

## 当前进度

已完成 MVP 主链路：

- **用户**：注册 / 登录、JWT 鉴权（强 / 弱）、用户信息
- **视频**：热度 Feed、关注 Feed、投稿上传（MinIO）、发布列表
- **互动**：点赞 / 取消点赞、点赞列表
  - 写路径：`Redis Lua`（实时态）+ 同步刷热度 → `Kafka` → Worker 仅异步落 MySQL
  - Kafka 失败会回滚 Redis 点赞态与热度，避免「写成功但消息丢了」导致不一致
  - 读路径：列表 / Feed 的已赞与计数走 Redis；主 Feed 按 `feed:hot_rank` 出流
- **社交**：关注 / 取关、关注列表、粉丝列表
- **评论**：发表 / 删除、评论列表（库成功后同步 Redis 评论计数；热度在写路径 ±5，不再投 Kafka 刷热度）
- **搜索**：用户 / 视频 ES 检索（IK）；冷启动 Bootstrap；注册 / 投稿发 Kafka 异步同步索引
- **缓存**：
  - 用户 / 视频静态信息旁路缓存（故障可降级 DB）
  - 互动：点赞 Set + 视频 stats Hash（Lua 原子写）；Kafka 消费幂等 `kafka:dedup`；热度 ZSet `feed:hot_rank`
  - 热度分 = 赞×2 + 评×5 + `(Unix()/3600)/1e6`；空榜时 Bootstrap 灌入；投稿后 `AddToHotRank`（时间偏置分）并失效视频静态缓存
  - JWT 会话白名单（登出 / 改密踢全端）
- **前端**：完整页面 + Mock 模式（默认可脱离后端联调）；双击底栏「首页」原地刷新 Feed

## 仓库结构

```
mini-tiktok/
├── tiktok-backend/          # Go API 服务
│   ├── cmd/server/          # 入口（HTTP + 互动 / 搜索同步 Consumer）
│   ├── config/              # 配置加载（示例见 config.example.yaml）
│   ├── deploy/
│   │   ├── mysql/           # 建表脚本
│   │   └── elasticsearch/   # ES 启动时装 IK
│   ├── docker-compose.yaml  # MySQL + Redis + MinIO + Kafka + ES
│   └── internal/
│       ├── web/             # HTTP Handler + 路由
│       ├── service/         # 业务逻辑
│       ├── worker/          # Kafka 互动落库 / 搜索同步消费者
│       ├── search/          # ES 索引、查询、Bootstrap
│       ├── repository/      # 数据访问
│       ├── cache/           # Redis 缓存（含热度榜）
│       ├── middleware/      # 鉴权中间件
│       ├── model/
│       ├── dto/
│       └── pkg/             # MySQL / Redis / Kafka / ES / JWT / MinIO / 响应封装
└── tiktok-frontend/         # React 前端
    └── src/
        ├── api/             # 接口客户端 + Mock
        ├── pages/           # Feed / 搜索 / 登录 / 投稿 / 主页 / 关系
        ├── components/
        └── auth/
```

## 快速开始

### 1. 基础设施

```bash
cd tiktok-backend
docker compose up -d
```

会启动：

- MySQL `localhost:3306`（库名 `tiktok_mvp`，root 密码见 `docker-compose.yaml`）
- Redis `localhost:6379`
- MinIO API `localhost:9000` / Console `localhost:9001`（admin / abcd1234，桶 `tiktok-mvp` 由 minio-init 创建）
- Kafka `localhost:9094`（KRaft 单节点）
- Elasticsearch `localhost:9200`（首次启动会装 IK 分词插件）

### 2. 后端

```bash
cd tiktok-backend
cp config/config.example.yaml config/config.yaml
# 填入 jwt.secret（≥32 字符）、MySQL / Redis / MinIO 凭证；Kafka / ES 默认可沿用 example
go run ./cmd/server
```

默认监听 `:8080`，健康检查：`GET /health`。进程内同时跑互动落库与搜索同步 Kafka Consumer；启动时若热度榜为空会从 MySQL Bootstrap。

### 3. 前端

```bash
cd tiktok-frontend
npm install
npm run dev
```

- 开发地址：`http://localhost:5173`
- 默认 `VITE_USE_MOCK=true`，不依赖后端即可浏览 Mock 数据
- Mock 账号：`nova` / `123456`（另有 `pixel`、`orbit`）

对接真实后端：

1. 后端跑在 `http://localhost:8080`（Vite 已将 `/api` 代理过去）
2. 在 `tiktok-frontend/.env` 设置 `VITE_USE_MOCK=false`
3. 重启 `npm run dev`

## 前端页面

| 路径 | 说明 |
|---|---|
| `/` | Feed 上下滑（关注 / 推荐；双击底栏「首页」刷新） |
| `/search` | 搜索用户 / 视频（无底栏） |
| `/login` | 登录 / 注册 |
| `/publish` | 投稿（需登录） |
| `/me` | 我的主页（需登录） |
| `/user/:id` | 他人主页 |
| `/user/:id/follow` | 关注列表 |
| `/user/:id/follower` | 粉丝列表 |

## API 概览

前缀：`/api/v1`。鉴权分三级：公开 / 弱鉴权（可选 Token）/ 强鉴权（必须登录）。

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| POST | `/user/register` | 公开 | 注册 |
| POST | `/user/login` | 公开 | 登录 |
| GET | `/user/info` | 弱 | 用户信息 |
| GET | `/feed` | 弱 | 热度视频流 |
| GET | `/feed/follow` | 强 | 关注视频流 |
| POST | `/publish/action` | 强 | 投稿 |
| GET | `/publish/list` | 弱 | 发布列表 |
| POST | `/favorite/action` | 强 | 点赞 / 取消 |
| GET | `/favorite/list` | 弱 | 点赞列表 |
| POST | `/comment/action` | 强 | 发评 / 删评 |
| GET | `/comment/list` | 公开 | 评论列表 |
| POST | `/relation/action` | 强 | 关注 / 取关 |
| GET | `/relation/follow/list` | 弱 | 关注列表 |
| GET | `/relation/follower/list` | 弱 | 粉丝列表 |
| GET | `/search/user` | 弱 | 搜用户 |
| GET | `/search/video` | 弱 | 搜视频 |

## 配置说明

后端本地配置文件为 `tiktok-backend/config/config.yaml`（已 gitignore），请从 `config.example.yaml` 复制后填写：

- `server.port`
- `jwt.secret` / `jwt.ttl`
- `mysql.*` / `redis.*` / `minio.*`
- `kafka.brokers` / `kafka.group_id` / `kafka.interaction_topic`
- `kafka.search_sync_topic` / `kafka.search_sync_group_id`
- `elasticsearch.addresses`

前端环境变量见 `tiktok-frontend` 目录下的 `.env`（可选）；关键项为 `VITE_USE_MOCK`。

## 开发说明

- 后端分层：`web → service → repository / cache / search`，鉴权在 middleware，Handler 不持有 JWT secret
- 点赞路径：`LikeOrUnlike`（Lua）有变更后写路径 `IncrHotRank`，再投 Kafka；Worker `SetNX` 幂等后只写 MySQL（不再刷热度）。发布失败回滚 Redis 与热度
- 评论仍同步写库，成功后 `IncrCommentCount` + 写路径 `IncrHotRank`（±5）
- 热度：`HotRankScore`；空榜 `BootstrapHotRank`；Feed 用 `ZRevRange feed:hot_rank`；`latest_time`/`next_time` 表示 offset
- 搜索：ES Bootstrap（用户索引为空时灌存量）；注册 / 投稿发搜索同步事件，由独立 Consumer 写索引
- Redis Key 约定：`user:info` / `video:info` / `video:liked:set` / `video:stats` / `feed:hot_rank` / `auth:sess` / `kafka:dedup`
- 前端详情也可参考 [`tiktok-frontend/README.md`](tiktok-frontend/README.md)
