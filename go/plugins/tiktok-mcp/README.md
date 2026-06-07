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

Plugin-local configuration:

Create `go/plugins/tiktok-mcp/.env` from `.env.example` and set:

```env
TIKTOK_CLIENT_KEY=your_tiktok_client_key
TIKTOK_CLIENT_SECRET=your_tiktok_client_secret
TIKTOK_REDIRECT_URI=http://127.0.0.1:8765/api/oauth/tiktok/callback
```

The MCP binary loads this file itself. You do not need to put these values in the workspace root `.env`.

Optional environment:

- `TIKTOK_TOKEN_DIR`, defaults to `~/.config/mcp-tiktok`
- `TIKTOK_API_BASE`, useful for tests
- `TIKTOK_AUTH_BASE`, useful for tests
