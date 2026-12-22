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
import { getToken } from '../lib/storage'
import { request } from './client'
import { mockApi, mockSetSession } from './mock'

const useMock = import.meta.env.VITE_USE_MOCK !== 'false'

function syncMockSession() {
  if (useMock) mockSetSession(getToken())
}

export const api = {
  async register(username: string, password: string): Promise<AuthData> {
    if (useMock) return mockApi.register(username, password)
    return request<AuthData>('/api/v1/user/register', {
      method: 'POST',
      auth: 'none',
      body: { username, password },
    })
  },

  async login(username: string, password: string): Promise<AuthData> {
    if (useMock) return mockApi.login(username, password)
    return request<AuthData>('/api/v1/user/login', {
      method: 'POST',
      auth: 'none',
      body: { username, password },
    })
  },

  async getUserInfo(userId?: number): Promise<User> {
    syncMockSession()
    if (useMock) return mockApi.getUserInfo(userId)
    return request<User>('/api/v1/user/info', {
      auth: userId ? 'optional' : 'required',
      query: { user_id: userId },
    })
  },

  async getFeed(latestTime?: number): Promise<FeedData> {
    syncMockSession()
    if (useMock) return mockApi.getFeed(latestTime)
    return request<FeedData>('/api/v1/feed', {
      query: { latest_time: latestTime },
    })
  },

  /** 关注信息流（强鉴权）；latest_time 为上一页末条 created_at 毫秒 */
  async getFollowFeed(latestTime?: number): Promise<FeedData> {
    syncMockSession()
    if (useMock) return mockApi.getFollowFeed(latestTime)
    return request<FeedData>('/api/v1/feed/follow', {
      auth: 'required',
      query: { latest_time: latestTime },
    })
  },

  async updateAvatar(file: File): Promise<UpdateAvatarData> {
    syncMockSession()
    if (useMock) return mockApi.updateAvatar(file)
    const formData = new FormData()
    formData.append('avatar', file)
    return request<UpdateAvatarData>('/api/v1/user/avatar', {
      method: 'POST',
      auth: 'required',
      formData,
    })
  },

  async publish(video: File, title: string) {
    syncMockSession()
    if (useMock) return mockApi.publish(video, title)
    const formData = new FormData()
    formData.append('video', video)
    formData.append('title', title)
    return request<{ video_id: number; play_url: string; cover_url: string }>(
      '/api/v1/publish/action',
      { method: 'POST', auth: 'required', formData },
    )
  },

  async publishList(userId: number): Promise<Video[]> {
    syncMockSession()
    if (useMock) return (await mockApi.publishList(userId)).video_list
    const data = await request<{ video_list: Video[] }>('/api/v1/publish/list', {
      auth: 'optional', // 弱鉴权：带 Token 才有 is_favorite 真值
      query: { user_id: userId },
    })
    return data.video_list
  },

  async favoriteAction(videoId: number, actionType: 1 | 2) {
    syncMockSession()
    if (useMock) return mockApi.favoriteAction(videoId, actionType)
    return request('/api/v1/favorite/action', {
      method: 'POST',
      auth: 'required',
      body: { video_id: videoId, action_type: actionType },
    })
  },

  async favoriteList(userId: number): Promise<Video[]> {
    syncMockSession()
    if (useMock) return (await mockApi.favoriteList(userId)).video_list
    const data = await request<{ video_list: Video[] }>('/api/v1/favorite/list', {
      auth: 'optional', // 弱鉴权：游客可刷；登录态留给 is_favorite
      query: { user_id: userId },
    })
    return data.video_list
  },

  async commentAction(
    videoId: number,
    actionType: 1 | 2,
    commentText?: string,
    commentId?: number,
  ): Promise<Comment | undefined> {
    syncMockSession()
    if (useMock) {
      const data = await mockApi.commentAction(videoId, actionType, commentText, commentId)
      return data.comment
    }
    const data = await request<{ comment?: Comment }>('/api/v1/comment/action', {
      method: 'POST',
      auth: 'required',
      body: {
        video_id: videoId,
        action_type: actionType,
        comment_text: commentText,
        comment_id: commentId,
      },
    })
    return data.comment
  },

  async commentList(videoId: number): Promise<Comment[]> {
    syncMockSession()
    if (useMock) return (await mockApi.commentList(videoId)).comment_list
    const data = await request<{ comment_list: Comment[] }>('/api/v1/comment/list', {
      auth: 'none',
      query: { video_id: videoId },
    })
    return data.comment_list
  },

  async relationAction(toUserId: number, actionType: 1 | 2) {
    syncMockSession()
    if (useMock) return mockApi.relationAction(toUserId, actionType)
    return request('/api/v1/relation/action', {
      method: 'POST',
      auth: 'required',
      body: { to_user_id: toUserId, action_type: actionType },
    })
  },

  async followList(userId: number): Promise<User[]> {
    syncMockSession()
    if (useMock) return (await mockApi.followList(userId)).user_list
    const data = await request<{ user_list: User[] }>('/api/v1/relation/follow/list', {
      auth: 'optional', // 弱鉴权：登录态才有 is_follow 真值
      query: { user_id: userId },
    })
    return data.user_list
  },

  async followerList(userId: number): Promise<User[]> {
    syncMockSession()
    if (useMock) return (await mockApi.followerList(userId)).user_list
    const data = await request<{ user_list: User[] }>('/api/v1/relation/follower/list', {
      auth: 'optional',
      query: { user_id: userId },
    })
    return data.user_list
  },

  async searchUsers(keyword: string, page = 1, size = 10): Promise<SearchUsersData> {
    syncMockSession()
    if (useMock) return mockApi.searchUsers(keyword, page, size)
    return request<SearchUsersData>('/api/v1/search/user', {
      auth: 'optional',
      query: { keyword, page, size },
    })
  },

  async searchVideos(keyword: string, page = 1, size = 10): Promise<SearchVideosData> {
    syncMockSession()
    if (useMock) return mockApi.searchVideos(keyword, page, size)
    return request<SearchVideosData>('/api/v1/search/video', {
      auth: 'optional',
      query: { keyword, page, size },
    })
  },

  /** 搜索落地页热度榜：复用 /api/v1/feed */
  async hotRank(limit = 10): Promise<Video[]> {
    syncMockSession()
    if (useMock) return mockApi.hotRank(limit)
    const data = await this.getFeed(0)
    return data.video_list.slice(0, limit)
  },
}

export function isMockMode() {
  return useMock
}
