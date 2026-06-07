---
name: tiktok-mcp
description: Use when a user asks TasteCode to work with TikTok through the bundled Go tiktok-mcp MCP server: OAuth/PKCE login, token status/refresh/revoke, Login Kit profile reads, Display API video reads, Content Posting API publishing/status checks, Research API queries, or debugging TikTok MCP scopes and calls.
---

# TikTok MCP

Use this skill when the user wants TasteCode to use the bundled TikTok MCP provider.

The current implementation is a plugin-owned Go stdio MCP server backed by TikTok Open API v2 endpoints. It stores OAuth tokens locally and returns structured JSON tool responses without exposing token values.

## Server Discovery

Call TikTok through the generic `mcp` runtime tool.

Preferred server name:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

If that server is not found, discover tools first:

```json
{"tool":"__list_tools"}
```

Then use the exact server name shown for TikTok. Do not guess short server names unless discovery shows them.

## First Check

Always check authentication, expiry, and granted scopes before calling TikTok API tools:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

Authenticated status includes fields like:

- `authenticated`
- `open_id`
- `scope`
- `is_expired`
- `expires_at`
- `seconds_until_expiry`
- `has_refresh_token`
- `token_file`

If `authenticated` is false, either guide the user through the Plugins page OAuth flow or use the MCP OAuth tools below. If `is_expired` is true and `has_refresh_token` is true, refresh first.

## Scope Rules

Only call tools covered by the stored token scopes. Check `tiktok_token_status` before selecting a tool.

Common scopes:

- `user.info.basic`: basic Login Kit profile fields such as `open_id`, `display_name`, and avatar fields.
- `user.info.profile`: profile fields such as username, bio, profile link, and verification status.
- `user.info.stats`: follower/following/likes/video counts.
- `video.list`: authenticated-user Display API video list/query.
- `video.publish`: Content Posting API creator info, video/photo publish initialization, and publish status.
- `research.data.basic`: Research API query and helper tools.

Do not call posting or research tools unless token status includes the required scope and the user has asked for that action.

If a TikTok tool fails with `scope`, `permission`, `not authorized`, `invalid_scope`, or an equivalent TikTok API error, explain that the TikTok Developer app must enable/approve the matching scope and the user must re-authorize with that scope.

## OAuth And Token Tools

### Initialize OAuth

Use this when the user needs to authenticate or re-authorize with additional scopes:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_oauth_init",
  "arguments": {
    "scopes": ["user.info.basic", "user.info.profile", "user.info.stats", "video.list"]
  }
}
```

The tool returns:

- `authorization_url`
- `redirect_uri`
- `state`
- `scopes`
- `instructions`

Tell the user to open `authorization_url`, authorize the TikTok app, and return the `code` and `state` from the redirect URL. Do not expose or log live authorization URLs unnecessarily.

The server persists the PKCE verifier so code exchange can still work after a server restart, but each authorization code/state pair should be treated as single-use.

### Exchange Authorization Code

After the user provides the redirect `code` and `state`:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_exchange_code",
  "arguments": {
    "code": "CODE_FROM_REDIRECT",
    "state": "STATE_FROM_OAUTH_INIT"
  }
}
```

The tool stores tokens locally and returns a safe summary such as `message`, `open_id`, `scope`, `expires_in`, and `token_file`. It does not return access or refresh tokens.

If exchange fails with `CODE_VERIFIER_NOT_FOUND`, restart OAuth with `tiktok_oauth_init`; stale callbacks cannot be reused after their verifier is consumed or expired.

### Refresh Token

If the access token is expired:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_refresh_token","arguments":{}}
```

Use only when `tiktok_token_status` shows `has_refresh_token: true`.

### Revoke Token

To disconnect the TikTok account:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_revoke_token","arguments":{}}
```

This attempts remote revocation when credentials are configured and always deletes local tokens when possible.

### Token Status

Use for auth checks and troubleshooting:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

## Login Kit And Display API Tools

### Authenticated User Profile

Use either `tiktok_login_get_user_info` or `tiktok_display_get_user_info`. In the current Go implementation both call `/v2/user/info/` for the authenticated user. The optional `open_id` argument on `tiktok_display_get_user_info` is a compatibility field and is ignored.

Login Kit form:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_login_get_user_info",
  "arguments": {
    "fields": [
      "open_id",
      "display_name",
      "avatar_url",
      "username",
      "profile_deep_link",
      "bio_description",
      "is_verified",
      "follower_count",
      "following_count",
      "likes_count",
      "video_count"
    ]
  }
}
```

Display compatibility form:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_display_get_user_info",
  "arguments": {
    "fields": ["open_id", "display_name", "username", "profile_deep_link"]
  }
}
```

If scopes are uncertain, start with minimal fields:

```json
{"fields":["open_id","display_name","avatar_url"]}
```

The result shape is usually:

```json
{"success":true,"data":{"user_info":{...}}}
```

### List Authenticated User Videos

Use this to list the authenticated TikTok account's videos. The current implementation lists videos for the authenticated token; `open_id` is accepted for compatibility but ignored.

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_display_list_videos",
  "arguments": {
    "max_count": 10,
    "cursor": 0,
    "fields": [
      "id",
      "title",
      "video_description",
      "create_time",
      "share_url",
      "cover_image_url",
      "duration",
      "like_count",
      "comment_count",
      "share_count",
      "view_count"
    ]
  }
}
```

`max_count` is clamped to 1-20. Use the returned TikTok response `cursor` and `has_more` fields for pagination when present.

The result shape is usually:

```json
{"success":true,"data":{"response":{"data":{"videos":[...]},"error":{"code":"ok"}}}}
```

### Query Known Video IDs

Use this only when you already have TikTok video IDs:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_display_query_videos",
  "arguments": {
    "video_ids": ["7640878589587524884"],
    "fields": ["id", "title", "share_url", "create_time", "cover_image_url"]
  }
}
```

Do not use this as a keyword, username, or hashtag search. TikTok Display API query is for known video IDs.

## Content Posting API Tools

Posting tools require `video.publish` and a TikTok Developer app approved for Content Posting API. Ask for explicit user confirmation before initiating any post.

### Get Creator Posting Capabilities

Always run this before posting so you can see available privacy levels and limits:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_posting_get_creator_info",
  "arguments": {}
}
```

### Initialize Video Post

The current Go implementation supports `PULL_FROM_URL` only. `video_url` is required and must point to a TikTok-acceptable URL from a verified domain. `video_path` / FILE_UPLOAD is not implemented yet.

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_posting_post_video",
  "arguments": {
    "title": "Caption text",
    "privacy_level": "SELF_ONLY",
    "video_url": "https://example.com/path/video.mp4",
    "post_mode": "DIRECT_POST",
    "disable_duet": false,
    "disable_comment": false,
    "disable_stitch": false
  }
}
```

Supported `privacy_level` values:

- `PUBLIC_TO_EVERYONE`
- `MUTUAL_FOLLOW_FRIENDS`
- `FOLLOWER_OF_CREATOR`
- `SELF_ONLY`

Supported `post_mode` values:

- `DIRECT_POST` (default)
- `MEDIA_UPLOAD` (uses TikTok inbox video init endpoint)

### Initialize Photo Carousel Post

Uses verified-domain image URLs and `PULL_FROM_URL` semantics:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_posting_post_images",
  "arguments": {
    "title": "Carousel caption",
    "privacy_level": "SELF_ONLY",
    "image_urls": ["https://example.com/image-1.jpg", "https://example.com/image-2.jpg"],
    "photo_cover_index": 1,
    "post_mode": "DIRECT_POST",
    "description": "Optional description",
    "disable_comment": false
  }
}
```

`image_urls` must contain 1-35 URLs. `photo_cover_index` is 1-based and clamped to the provided image range. The implementation sets `auto_add_music: true`.

### Check Publish Status

After a post init call returns a `publish_id`:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_posting_check_status",
  "arguments": {"publish_id": "PUBLISH_ID_FROM_INIT"}
}
```

### Wait For Publish Completion

Polls until `PUBLISH_COMPLETE`, `FAILED`, cancellation, or timeout:

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_posting_wait_for_post",
  "arguments": {
    "publish_id": "PUBLISH_ID_FROM_INIT",
    "timeout_seconds": 120,
    "poll_interval_seconds": 5
  }
}
```

`timeout_seconds` is clamped to 10-600. `poll_interval_seconds` is clamped to 3-30.

## Research API Tools

Research tools require `research.data.basic` and a TikTok Developer app approved for the Research API. These tools are not replacements for Display API video listing; use them only when research scope is present.

### Raw Research Query

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_research_query",
  "arguments": {
    "sql": "SELECT video_id, create_time, desc WHERE create_time >= 1717200000 LIMIT 10"
  }
}
```

### Query By Hashtag

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_research_query_by_hashtag",
  "arguments": {
    "hashtag": "tastecode",
    "days_ago": 7,
    "limit": 20
  }
}
```

The implementation strips a leading `#`, clamps `days_ago` to 1-90, clamps `limit` to 1-100, and generates a SQL-like query ordered by create time.

### Top By Engagement

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_research_top_by_engagement",
  "arguments": {
    "days_ago": 7,
    "limit": 20
  }
}
```

The generated query orders by a simple engagement expression: likes plus weighted shares.

### Count By Hashtag

```json
{
  "server": "tastecode-plugin-tiktok-mcp-tiktok",
  "tool": "tiktok_research_count_by_hashtag",
  "arguments": {
    "hashtag": "tastecode",
    "days_ago": 30
  }
}
```

This calls the Research aggregate endpoint.

## Configuration Notes

The plugin can load TikTok credentials from environment variables or from a plugin-local `.env` file. Prefer creating `go/plugins/tiktok-mcp/.env` from `go/plugins/tiktok-mcp/.env.example` with:

```env
TIKTOK_CLIENT_KEY=your_tiktok_client_key
TIKTOK_CLIENT_SECRET=your_tiktok_client_secret
TIKTOK_REDIRECT_URI=http://127.0.0.1:8765/api/oauth/tiktok/callback
```

Optional settings:

- `TIKTOK_TOKEN_DIR`, default `~/.config/mcp-tiktok`
- `TIKTOK_API_BASE`, default `https://open.tiktokapis.com`
- `TIKTOK_AUTH_BASE`, default `https://www.tiktok.com/v2/auth/authorize/`
- `TIKTOK_MCP_ENV_FILE`, explicit path to a dotenv file

The redirect URI must match the TikTok Developer app configuration exactly.

## Output Guidance

Summarize only useful TikTok fields. Do not expose access tokens, refresh tokens, OAuth codes, authorization URLs with live codes, or full signed media URLs when a short summary is enough.

For profile calls, present:

- display name
- username
- profile link
- follower/following/likes/video counts when available
- open id only when needed for debugging

For video lists, present:

- title or description
- video id
- share URL
- create time
- available engagement/view counts

For posting calls, present:

- publish id
- status
- privacy level/post mode used
- next action, such as checking status or waiting for completion

For research calls, present concise rows/counts and mention query constraints such as lookback days and limit.

## Troubleshooting

If model-facing calls fail:

1. Run `tiktok_token_status`.
2. If expired and refresh is available, run `tiktok_refresh_token`.
3. Run `mcp` with `__list_tools` and verify the TikTok server/tool names are visible.
4. Use the exact server name from discovery.
5. Check whether the failed tool requires a scope absent from token status.
6. If OAuth exchange fails with PKCE state/verifier errors, restart login with `tiktok_oauth_init`; stale callbacks cannot be reused.
7. If posting fails with URL or source errors, verify the media URL is on an approved/verified domain and remember FILE_UPLOAD is not implemented.
8. If the Plugins page succeeds but model-facing `mcp` calls fail, call `__list_tools` first to refresh MCP discovery, then retry the exact TikTok server/tool pair.

Common implementation-specific errors:

- `NOT_AUTHENTICATED`: authenticate with OAuth first.
- `TOKEN_EXPIRED`: call `tiktok_refresh_token` if a refresh token exists.
- `MISSING_CLIENT_KEY` or `MISSING_CLIENT_SECRET`: configure `.env` or plugin secrets.
- `CODE_VERIFIER_NOT_FOUND`: restart OAuth and exchange the new callback.
- `NOT_IMPLEMENTED` for video posting: local FILE_UPLOAD is not implemented; use `video_url`.
- `INVALID_ARGUMENT` for listing/posting: check required fields and clamped ranges.
