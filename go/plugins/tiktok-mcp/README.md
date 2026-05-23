# TikTok MCP

Go implementation of the TikTok MCP server, using `github.com/mark3labs/mcp-go`.
It mirrors the tool surface from `github.com/autobytaste-lab/mcp-tiktok`:

- OAuth: `tiktok_oauth_init`, `tiktok_exchange_code`, `tiktok_refresh_token`, `tiktok_revoke_token`, `tiktok_token_status`
- Login Kit: `tiktok_login_get_user_info`
- Display API: `tiktok_display_query_videos`, `tiktok_display_list_videos`, `tiktok_display_get_user_info`
- Content Posting API: `tiktok_posting_get_creator_info`, `tiktok_posting_post_video`, `tiktok_posting_post_images`, `tiktok_posting_check_status`, `tiktok_posting_wait_for_post`
- Research API: `tiktok_research_query`, `tiktok_research_query_by_hashtag`, `tiktok_research_top_by_engagement`, `tiktok_research_count_by_hashtag`

Build:

```sh
go build -o plugins/tiktok-mcp/bin/tiktok-mcp ./plugins/tiktok-mcp
```

Required environment:

- `TIKTOK_CLIENT_KEY`
- `TIKTOK_REDIRECT_URI`, defaults to `http://localhost:3000/callback`

Optional environment:

- `TIKTOK_TOKEN_DIR`, defaults to `~/.config/mcp-tiktok`
- `TIKTOK_API_BASE`, useful for tests
- `TIKTOK_AUTH_BASE`, useful for tests
