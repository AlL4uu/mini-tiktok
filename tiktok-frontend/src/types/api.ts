export type ApiResponse<T> = {
  code: number
  msg: string
  data: T
}

export type User = {
  id: number
  username: string
  avatar: string
  follow_count: number
  follower_count: number
  total_favorited: number
  is_follow: boolean
}

export type Video = {
  id: number
  author: User
  play_url: string
  cover_url: string
  title: string
  favorite_count: number
  comment_count: number
  created_at: number
  is_favorite: boolean
}

/** 评论者精简信息（与后端 CommentUser 对齐；不含关注计数） */
export type CommentUser = {
  id: number
  username: string
  avatar: string
}

export type Comment = {
  id: number
  user: CommentUser
  video_id: number
  content: string
  created_at: number
}

export type AuthData = {
  user_id: number
  token: string
}

export type FeedData = {
  next_time: number
  video_list: Video[]
}

export type SearchUsersData = {
  user_list: User[]
  has_more: boolean
}

export type SearchVideosData = {
  video_list: Video[]
  has_more: boolean
}

export type UpdateAvatarData = {
  avatar_url: string
}
