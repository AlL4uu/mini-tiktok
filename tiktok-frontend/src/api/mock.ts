import type {
  AuthData,
  Comment,
  FeedData,
  SearchUsersData,
  SearchVideosData,
  UpdateAvatarData,
  User,
  Video,
} from '../types/api'
import { ApiError } from './client'

const SAMPLE_COVER = '/feed-cover.jpg'
const SAMPLE_TITLES = [
  'Token 与上下文窗口',
  '角色体系中的 tool',
  '函数调用 Function Calling',
  'Agent 循环 · ReAct',
  '上下文裁剪策略',
  '工具结果回灌模型',
]

type Db = {
  users: User[]
  passwords: Record<number, string>
  videos: Video[]
  comments: Comment[]
  likes: Set<string>
  follows: Set<string>
  nextUserId: number
  nextVideoId: number
  nextCommentId: number
}

function likeKey(userId: number, videoId: number) {
  return `${userId}:${videoId}`
}

function followKey(userId: number, toUserId: number) {
  return `${userId}:${toUserId}`
}

function makeUser(id: number, username: string): User {
  return {
    id,
    username,
    avatar: '',
    follow_count: 0,
    follower_count: 0,
    total_favorited: 0,
    is_follow: false,
  }
}

function seed(): Db {
  const authors = [makeUser(1, 'nova'), makeUser(2, 'pixel'), makeUser(3, 'orbit')]
  const now = Date.now()
  const videos: Video[] = SAMPLE_TITLES.map((title, i) => {
    const author = authors[i % authors.length]
    return {
      id: i + 1,
      author: { ...author },
      play_url: SAMPLE_COVER,
      cover_url: SAMPLE_COVER,
      title,
      favorite_count: 12 + i * 7,
      comment_count: 0,
      created_at: now - i * 60_000,
      is_favorite: false,
    }
  })

  authors[0].total_favorited = videos
    .filter((v) => v.author.id === 1)
    .reduce((sum, v) => sum + v.favorite_count, 0)
  authors[1].total_favorited = videos
    .filter((v) => v.author.id === 2)
    .reduce((sum, v) => sum + v.favorite_count, 0)
  authors[2].total_favorited = videos
    .filter((v) => v.author.id === 3)
    .reduce((sum, v) => sum + v.favorite_count, 0)

  return {
    users: authors,
    passwords: { 1: '123456', 2: '123456', 3: '123456' },
    videos,
    comments: [],
    likes: new Set(),
    follows: new Set(),
    nextUserId: 4,
    nextVideoId: videos.length + 1,
    nextCommentId: 1,
  }
}

const db = seed()
let currentUserId: number | null = null

function delay(ms = 180) {
  return new Promise((r) => setTimeout(r, ms))
}

function requireUser() {
  if (!currentUserId) throw new ApiError(40101, '请先登录')
  return currentUserId
}

function findUser(id: number) {
  const user = db.users.find((u) => u.id === id)
  if (!user) throw new ApiError(40401, '用户不存在')
  return user
}

function withViewerFlags(user: User, viewerId: number | null): User {
  return {
    ...user,
    is_follow: viewerId ? db.follows.has(followKey(viewerId, user.id)) : false,
  }
}

function withVideoFlags(video: Video, viewerId: number | null): Video {
  return {
    ...video,
    author: withViewerFlags(findUser(video.author.id), viewerId),
    is_favorite: viewerId ? db.likes.has(likeKey(viewerId, video.id)) : false,
  }
}

function tokenFor(userId: number) {
  return `mock-token-${userId}`
}

export function mockSetSession(token: string | null) {
  if (!token) {
    currentUserId = null
    return
  }
  const m = /^mock-token-(\d+)$/.exec(token)
  currentUserId = m ? Number(m[1]) : null
}

export const mockApi = {
  async register(username: string, password: string): Promise<AuthData> {
    await delay()
    if (!username || !password) throw new ApiError(40001, '用户名或密码不能为空')
    if (db.users.some((u) => u.username === username)) {
      throw new ApiError(40901, '用户名已存在')
    }
    const user = makeUser(db.nextUserId++, username)
    db.users.push(user)
    db.passwords[user.id] = password
    currentUserId = user.id
    return { user_id: user.id, token: tokenFor(user.id) }
  },

  async login(username: string, password: string): Promise<AuthData> {
    await delay()
    const user = db.users.find((u) => u.username === username)
    if (!user || db.passwords[user.id] !== password) {
      throw new ApiError(40001, '用户名或密码错误')
    }
    currentUserId = user.id
    return { user_id: user.id, token: tokenFor(user.id) }
  },

  async getUserInfo(userId?: number): Promise<User> {
    await delay()
    const viewerId = currentUserId
    const targetId = userId ?? viewerId
    if (!targetId) throw new ApiError(40101, '请先登录')
    return withViewerFlags(findUser(targetId), viewerId)
  },

  async getFeed(latestTime?: number): Promise<FeedData> {
    await delay()
    const cursor = latestTime ?? Date.now()
    const list = db.videos
      .filter((v) => v.created_at < cursor)
      .sort((a, b) => b.created_at - a.created_at)
      .slice(0, 10)
      .map((v) => withVideoFlags(v, currentUserId))
    const next_time = list.length ? list[list.length - 1].created_at : 0
    return { next_time, video_list: list }
  },

  async getFollowFeed(latestTime?: number): Promise<FeedData> {
    await delay()
    const userId = requireUser()
    const following = new Set(
      [...db.follows]
        .filter((k) => k.startsWith(`${userId}:`))
        .map((k) => Number(k.split(':')[1])),
    )
    const cursor = latestTime && latestTime > 0 ? latestTime : Number.MAX_SAFE_INTEGER
    const list = db.videos
      .filter((v) => following.has(v.author.id) && v.created_at < cursor)
      .sort((a, b) => b.created_at - a.created_at)
      .slice(0, 10)
      .map((v) => withVideoFlags(v, currentUserId))
    const next_time = list.length === 10 ? list[list.length - 1].created_at : 0
    return { next_time, video_list: list }
  },

  async updateAvatar(file: File): Promise<UpdateAvatarData> {
    await delay(280)
    const userId = requireUser()
    const okType =
      file.type === 'image/jpeg' ||
      file.type === 'image/jpg' ||
      file.type === 'image/png' ||
      /\.(jpe?g|png)$/i.test(file.name)
    if (!okType || file.size <= 0 || file.size > 2 * 1024 * 1024) {
      throw new ApiError(40001, '头像须为 JPG/PNG 且不超过 2MB')
    }
    const avatar = URL.createObjectURL(file)
    const user = findUser(userId)
    user.avatar = avatar
    for (const v of db.videos) {
      if (v.author.id === userId) v.author.avatar = avatar
    }
    return { avatar_url: avatar }
  },

  async publish(video: File, title: string): Promise<{ video_id: number; play_url: string; cover_url: string }> {
    await delay(400)
    const userId = requireUser()
    if (!title.trim() || title.length > 140) throw new ApiError(40001, '标题需为 1~140 字')
    if (!video.type.includes('mp4') && !video.name.toLowerCase().endsWith('.mp4')) {
      throw new ApiError(40001, '仅支持 MP4')
    }
    if (video.size > 50 * 1024 * 1024) throw new ApiError(40001, '视频不能超过 50MB')
    const play_url = URL.createObjectURL(video)
    const item: Video = {
      id: db.nextVideoId++,
      author: { ...findUser(userId) },
      play_url,
      cover_url: '',
      title: title.trim(),
      favorite_count: 0,
      comment_count: 0,
      created_at: Date.now(),
      is_favorite: false,
    }
    db.videos.unshift(item)
    return { video_id: item.id, play_url, cover_url: '' }
  },

  async publishList(userId: number): Promise<{ video_list: Video[] }> {
    await delay()
    const list = db.videos
      .filter((v) => v.author.id === userId)
      .sort((a, b) => b.created_at - a.created_at)
      .map((v) => withVideoFlags(v, currentUserId))
    return { video_list: list }
  },

  async favoriteAction(videoId: number, actionType: 1 | 2): Promise<Record<string, never>> {
    await delay()
    const userId = requireUser()
    const video = db.videos.find((v) => v.id === videoId)
    if (!video) throw new ApiError(40401, '视频不存在')
    const key = likeKey(userId, videoId)
    const author = findUser(video.author.id)
    if (actionType === 1) {
      if (!db.likes.has(key)) {
        db.likes.add(key)
        video.favorite_count += 1
        author.total_favorited += 1
      }
    } else {
      if (db.likes.has(key)) {
        db.likes.delete(key)
        video.favorite_count = Math.max(0, video.favorite_count - 1)
        author.total_favorited = Math.max(0, author.total_favorited - 1)
      }
    }
    return {}
  },

  async favoriteList(userId: number): Promise<{ video_list: Video[] }> {
    await delay()
    const ids = [...db.likes]
      .filter((k) => k.startsWith(`${userId}:`))
      .map((k) => Number(k.split(':')[1]))
    const list = db.videos
      .filter((v) => ids.includes(v.id))
      .sort((a, b) => b.created_at - a.created_at)
      .map((v) => withVideoFlags(v, currentUserId))
    return { video_list: list }
  },

  async commentAction(
    videoId: number,
    actionType: 1 | 2,
    commentText?: string,
    commentId?: number,
  ): Promise<{ comment?: Comment }> {
    await delay()
    const userId = requireUser()
    const video = db.videos.find((v) => v.id === videoId)
    if (!video) throw new ApiError(40401, '视频不存在')
    if (actionType === 1) {
      const text = (commentText || '').trim()
      if (!text || text.length > 500) throw new ApiError(40001, '评论内容不合法')
      const comment: Comment = {
        id: db.nextCommentId++,
        user: withViewerFlags(findUser(userId), currentUserId),
        video_id: videoId,
        content: text,
        created_at: Date.now(),
      }
      db.comments.unshift(comment)
      video.comment_count += 1
      return { comment }
    }
    const comment = db.comments.find((c) => c.id === commentId)
    if (!comment) throw new ApiError(40401, '评论不存在')
    if (comment.user.id !== userId) throw new ApiError(40301, '无权删除该评论')
    db.comments = db.comments.filter((c) => c.id !== commentId)
    video.comment_count = Math.max(0, video.comment_count - 1)
    return {}
  },

  async commentList(videoId: number): Promise<{ comment_list: Comment[] }> {
    await delay()
    const list = db.comments
      .filter((c) => c.video_id === videoId)
      .sort((a, b) => b.created_at - a.created_at)
      .map((c) => ({ ...c, user: withViewerFlags(findUser(c.user.id), currentUserId) }))
    return { comment_list: list }
  },

  async relationAction(toUserId: number, actionType: 1 | 2): Promise<Record<string, never>> {
    await delay()
    const userId = requireUser()
    if (userId === toUserId) throw new ApiError(40001, '不能关注自己')
    findUser(toUserId)
    const key = followKey(userId, toUserId)
    const me = findUser(userId)
    const target = findUser(toUserId)
    if (actionType === 1) {
      if (!db.follows.has(key)) {
        db.follows.add(key)
        me.follow_count += 1
        target.follower_count += 1
      }
    } else if (db.follows.has(key)) {
      db.follows.delete(key)
      me.follow_count = Math.max(0, me.follow_count - 1)
      target.follower_count = Math.max(0, target.follower_count - 1)
    }
    return {}
  },

  async followList(userId: number): Promise<{ user_list: User[] }> {
    await delay()
    const ids = [...db.follows]
      .filter((k) => k.startsWith(`${userId}:`))
      .map((k) => Number(k.split(':')[1]))
    return { user_list: ids.map((id) => withViewerFlags(findUser(id), currentUserId)) }
  },

  async followerList(userId: number): Promise<{ user_list: User[] }> {
    await delay()
    const ids = [...db.follows]
      .filter((k) => k.endsWith(`:${userId}`))
      .map((k) => Number(k.split(':')[0]))
    return { user_list: ids.map((id) => withViewerFlags(findUser(id), currentUserId)) }
  },

  async searchUsers(keyword: string, page = 1, size = 10): Promise<SearchUsersData> {
    await delay(220)
    const q = keyword.trim().toLowerCase()
    if (!q) return { user_list: [], has_more: false }
    const all = db.users
      .filter((u) => u.username.toLowerCase().includes(q))
      .map((u) => withViewerFlags(u, currentUserId))
    const start = Math.max(0, (page - 1) * size)
    const user_list = all.slice(start, start + size)
    return { user_list, has_more: start + user_list.length < all.length }
  },

  async searchVideos(keyword: string, page = 1, size = 10): Promise<SearchVideosData> {
    await delay(220)
    const q = keyword.trim().toLowerCase()
    if (!q) return { video_list: [], has_more: false }
    const all = db.videos
      .filter(
        (v) =>
          v.title.toLowerCase().includes(q) ||
          v.author.username.toLowerCase().includes(q),
      )
      .sort((a, b) => b.favorite_count - a.favorite_count)
      .map((v) => {
        const item = withVideoFlags(v, currentUserId)
        const idx = item.title.toLowerCase().indexOf(q)
        if (idx >= 0) {
          const end = idx + q.length
          item.title =
            item.title.slice(0, idx) +
            '<em>' +
            item.title.slice(idx, end) +
            '</em>' +
            item.title.slice(end)
        }
        return item
      })
    const start = Math.max(0, (page - 1) * size)
    const video_list = all.slice(start, start + size)
    return { video_list, has_more: start + video_list.length < all.length }
  },

  async hotRank(limit = 10): Promise<Video[]> {
    await delay(160)
    return [...db.videos]
      .sort((a, b) => b.favorite_count - a.favorite_count || b.created_at - a.created_at)
      .slice(0, limit)
      .map((v) => withVideoFlags(v, currentUserId))
  },
}
