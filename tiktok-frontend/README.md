# mini 前端（tiktok-frontend）

React + TypeScript + Vite。接口契约对齐 `Kick-off/03-TechDesign.md`。

## 启动

```bash
cd tiktok-frontend
npm install
npm run dev
```

默认 `VITE_USE_MOCK=true`，不依赖后端即可刷 Mock 视频。

Mock 账号：`nova` / `123456`（另有 `pixel`、`orbit`）。

## 对接后端

1. 后端监听 `http://localhost:8080`（Vite 已把 `/api` 代理过去）。
2. `.env` 里设 `VITE_USE_MOCK=false`。
3. 重启 `npm run dev`。

## 页面

| 路径 | 说明 |
|---|---|
| `/` | Feed 上下滑 |
| `/login` | 登录 / 注册 |
| `/publish` | 投稿（需登录） |
| `/me` | 我的主页（需登录） |
| `/user/:id` | 他人主页 |
| `/user/:id/follow` | 关注列表 |
| `/user/:id/follower` | 粉丝列表 |
