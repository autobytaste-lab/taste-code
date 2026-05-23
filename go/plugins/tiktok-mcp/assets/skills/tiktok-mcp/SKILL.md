---
name: tiktok-mcp
description: Use when a user asks TasteCode to work with TikTok through the bundled tiktok-mcp MCP server: checking OAuth status, reading TikTok Login Kit profile/stats, listing authenticated-user videos, querying known video IDs, or debugging TikTok MCP calls and scopes.
---

# TikTok MCP

Use this skill when the user wants TasteCode to use the bundled TikTok MCP provider.

## Current Server

Call TikTok through the generic `mcp` runtime tool.

Preferred server name:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

If that server is not found, discover tools first:

```json
{"tool":"__list_tools"}
```

Then use the server name shown for TikTok. Do not guess short server names unless discovery shows them.

## First Check

Always check authentication and granted scopes before calling TikTok API tools:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

Expected authenticated fields include:

- `authenticated: true`
- `open_id`
- `scope`
- `seconds_until_expiry`

If `authenticated` is false, tell the user to open the TasteCode Plugins page, enable TikTok MCP, and complete Login Kit OAuth.

## Granted Scopes In This App

The known working scopes for this setup are:

- `user.info.basic`
- `user.info.profile`
- `user.info.stats`
- `video.list`

Use only tools covered by these scopes unless the user confirms the TikTok Developer app has additional approved scopes.

Do not call posting or research tools unless the token status includes the required scope:

- Posting tools require `video.publish`.
- Research tools require `research.data.basic`.

If a TikTok tool fails with `scope`, `permission`, `not authorized`, or `invalid_scope`, explain that the TikTok Developer app must enable/approve the matching scope and the user must re-authorize.

## Working Tools

### Token Status

Use for auth checks and troubleshooting:

```json
{"server":"tastecode-plugin-tiktok-mcp-tiktok","tool":"tiktok_token_status","arguments":{}}
```

### User Profile And Stats

Use for the authenticated user's profile and stats:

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

Keep requested fields scoped to what the token has. If unsure, start with:

```json
{"fields":["open_id","display_name","username"]}
```

### List Authenticated User Videos

Use this to list the authenticated TikTok account's public videos:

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
      "create_time",
      "share_url",
      "cover_image_url",
      "like_count",
      "comment_count",
      "share_count",
      "view_count"
    ]
  }
}
```

Use the returned `cursor` and `has_more` for pagination.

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

Do not use this as a keyword or hashtag search. TikTok Display API query is for known video IDs.

## Output Guidance

Summarize only the useful TikTok fields. Do not expose access tokens, refresh tokens, OAuth codes, authorization URLs with live codes, or full signed media URLs when a short summary is enough.

For video lists, present:

- title
- video id
- share URL
- create time
- available counts

For profile calls, present:

- display name
- username
- open id only when needed for debugging
- profile link
- follower/following/likes/video counts

## Troubleshooting

If model-facing calls fail:

1. Run `tiktok_token_status`.
2. Run `mcp` with `__list_tools` and verify the TikTok server/tool names are visible.
3. Use the exact server name from discovery.
4. Check whether the failed tool requires a scope absent from token status.
5. If OAuth just succeeded but exchange fails with PKCE state, restart login from the Plugins page; stale callbacks cannot be reused after their verifier is consumed or expired.

If the Plugins page succeeds but model-facing `mcp` calls fail, call `__list_tools` first to refresh MCP discovery, then retry the exact TikTok server/tool pair.
