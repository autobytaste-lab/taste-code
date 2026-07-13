// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

type Runtime struct {
	cfg      Config
	store    TokenStore
	client   *TikTokClient
	pkceMu   sync.Mutex
	verifier map[string]string
}

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	httpClient := &http.Client{Timeout: cfg.HTTPTimeout}
	return NewRuntime(cfg, httpClient), nil
}

func NewRuntime(cfg Config, httpClient *http.Client) *Runtime {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.HTTPTimeout}
	}
	return &Runtime{
		cfg:      cfg,
		store:    NewTokenStore(cfg.TokenDir),
		client:   NewTikTokClient(cfg.APIBaseURL, httpClient),
		verifier: map[string]string{},
	}
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		ServerName,
		r.cfg.Version,
		mcpserver.WithToolCapabilities(false),
		mcpserver.WithRecovery(),
	)

	r.registerOAuthTools(s)
	r.registerLoginTools(s)
	r.registerDisplayTools(s)
	r.registerPostingTools(s)
	r.registerResearchTools(s)
	return s
}

func (r *Runtime) registerOAuthTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"tiktok_oauth_init",
		mcp.WithDescription("Initialize TikTok OAuth 2.0 with PKCE. Returns an authorization URL for the user to open."),
		mcp.WithArray("scopes", mcp.Description("OAuth scopes to request. Default: user.info.basic."), mcp.WithStringItems(mcp.Enum("user.info.basic", "user.info.profile", "user.info.stats", "user.info.email", "user.info.phone_number", "video.list", "video.publish", "research.data.basic"))),
		mcp.WithString("state", mcp.Description("Optional CSRF state. Auto-generated when omitted.")),
	), r.oauthInitHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_exchange_code",
		mcp.WithDescription("Exchange a TikTok OAuth authorization code for tokens. Tokens are stored locally and never returned."),
		mcp.WithString("code", mcp.Required(), mcp.Description("Authorization code from the TikTok redirect URL.")),
		mcp.WithString("state", mcp.Required(), mcp.Description("State returned by tiktok_oauth_init.")),
	), r.exchangeCodeHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_refresh_token",
		mcp.WithDescription("Refresh the stored TikTok access token with the stored refresh token."),
	), r.refreshTokenHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_revoke_token",
		mcp.WithDescription("Revoke the current TikTok token and delete the local token file."),
	), r.revokeTokenHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_token_status",
		mcp.WithDescription("Check TikTok token presence, expiry, and scopes without exposing token values."),
	), r.tokenStatusHandler)
}

func (r *Runtime) registerLoginTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"tiktok_login_get_user_info",
		mcp.WithDescription("Get the authenticated user's Login Kit profile fields."),
		mcp.WithArray("fields", mcp.Description("Profile fields to retrieve."), mcp.WithStringItems(mcp.Enum("open_id", "union_id", "display_name", "avatar_url", "avatar_url_100", "avatar_large_url", "bio_description", "profile_deep_link", "is_verified", "username", "follower_count", "following_count", "likes_count", "video_count"))),
	), r.loginGetUserInfoHandler)
}

func (r *Runtime) registerDisplayTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"tiktok_display_query_videos",
		mcp.WithDescription("Query TikTok Display API video details by video IDs for the authenticated user."),
		mcp.WithArray("video_ids", mcp.Required(), mcp.Description("TikTok video IDs to query."), mcp.WithStringItems()),
		mcp.WithArray("fields", mcp.Description("Video fields to retrieve."), mcp.WithStringItems()),
	), r.displayQueryVideosHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_display_list_videos",
		mcp.WithDescription("List videos for a TikTok open_id via Display API."),
		mcp.WithString("open_id", mcp.Description("Ignored compatibility field. TikTok v2 lists videos for the authenticated user.")),
		mcp.WithNumber("max_count", mcp.Description("Maximum results, 1-20. Default 10.")),
		mcp.WithNumber("cursor", mcp.Description("Pagination cursor. Default 0.")),
		mcp.WithArray("fields", mcp.Description("Video fields to retrieve."), mcp.WithStringItems()),
	), r.displayListVideosHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_display_get_user_info",
		mcp.WithDescription("Get a TikTok user profile by open_id via Display API."),
		mcp.WithString("open_id", mcp.Description("Ignored compatibility field. TikTok v2 returns the authenticated user's profile.")),
		mcp.WithArray("fields", mcp.Description("Profile fields to retrieve."), mcp.WithStringItems()),
	), r.displayGetUserInfoHandler)
}

func (r *Runtime) registerPostingTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"tiktok_posting_get_creator_info",
		mcp.WithDescription("Query the authenticated creator's posting capabilities."),
	), r.postingCreatorInfoHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_posting_post_video",
		mcp.WithDescription("Initialize a TikTok video post using PULL_FROM_URL from a verified domain."),
		mcp.WithString("title", mcp.Required(), mcp.MaxLength(2200), mcp.Description("Video caption/title.")),
		mcp.WithString("privacy_level", mcp.Required(), mcp.Enum("PUBLIC_TO_EVERYONE", "MUTUAL_FOLLOW_FRIENDS", "FOLLOWER_OF_CREATOR", "SELF_ONLY")),
		mcp.WithString("video_url", mcp.Description("Verified-domain video URL for PULL_FROM_URL.")),
		mcp.WithString("video_path", mcp.Description("Reserved for future FILE_UPLOAD support.")),
		mcp.WithString("post_mode", mcp.Enum("DIRECT_POST", "MEDIA_UPLOAD"), mcp.Description("Post mode. Default DIRECT_POST.")),
		mcp.WithBoolean("disable_duet"),
		mcp.WithBoolean("disable_comment"),
		mcp.WithBoolean("disable_stitch"),
	), r.postingPostVideoHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_posting_post_images",
		mcp.WithDescription("Initialize a TikTok photo carousel post using verified-domain image URLs."),
		mcp.WithString("title", mcp.Required(), mcp.MaxLength(2200)),
		mcp.WithString("privacy_level", mcp.Required(), mcp.Enum("PUBLIC_TO_EVERYONE", "MUTUAL_FOLLOW_FRIENDS", "FOLLOWER_OF_CREATOR", "SELF_ONLY")),
		mcp.WithArray("image_urls", mcp.Required(), mcp.MinItems(1), mcp.MaxItems(35), mcp.WithStringItems()),
		mcp.WithNumber("photo_cover_index", mcp.Description("1-based cover image index. Default 1.")),
		mcp.WithString("post_mode", mcp.Enum("DIRECT_POST", "MEDIA_UPLOAD"), mcp.Description("Default DIRECT_POST.")),
		mcp.WithString("description"),
		mcp.WithBoolean("disable_comment"),
	), r.postingPostImagesHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_posting_check_status",
		mcp.WithDescription("Check a TikTok publish status by publish_id."),
		mcp.WithString("publish_id", mcp.Required()),
	), r.postingCheckStatusHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_posting_wait_for_post",
		mcp.WithDescription("Poll TikTok publish status until completion, failure, or timeout."),
		mcp.WithString("publish_id", mcp.Required()),
		mcp.WithNumber("timeout_seconds", mcp.Description("Timeout in seconds, 10-600. Default 120.")),
		mcp.WithNumber("poll_interval_seconds", mcp.Description("Poll interval in seconds, 3-30. Default 5.")),
	), r.postingWaitForPostHandler)
}

func (r *Runtime) registerResearchTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"tiktok_research_query",
		mcp.WithDescription("Execute a TikTok Research API SQL-like query."),
		mcp.WithString("sql", mcp.Required()),
	), r.researchQueryHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_research_query_by_hashtag",
		mcp.WithDescription("Query TikTok Research API videos by hashtag over the last N days."),
		mcp.WithString("hashtag", mcp.Required()),
		mcp.WithNumber("days_ago", mcp.Description("Lookback days, 1-90. Default 7.")),
		mcp.WithNumber("limit", mcp.Description("Result limit, 1-100. Default 20.")),
	), r.researchQueryByHashtagHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_research_top_by_engagement",
		mcp.WithDescription("Query TikTok Research API top videos by engagement over the last N days."),
		mcp.WithNumber("days_ago", mcp.Description("Lookback days, 1-90. Default 7.")),
		mcp.WithNumber("limit", mcp.Description("Result limit, 1-100. Default 20.")),
	), r.researchTopByEngagementHandler)

	s.AddTool(mcp.NewTool(
		"tiktok_research_count_by_hashtag",
		mcp.WithDescription("Count TikTok Research API videos for a hashtag over the last N days."),
		mcp.WithString("hashtag", mcp.Required()),
		mcp.WithNumber("days_ago", mcp.Description("Lookback days, 1-90. Default 7.")),
	), r.researchCountByHashtagHandler)
}

func (r *Runtime) oauthInitHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.cfg.ClientKey == "" {
		return errorResult("MISSING_CLIENT_KEY", "TIKTOK_CLIENT_KEY environment variable is not set.")
	}
	state := strings.TrimSpace(req.GetString("state", ""))
	if state == "" {
		generated, err := newState()
		if err != nil {
			return errorResult("STATE_GENERATION_FAILED", err.Error())
		}
		state = generated
	}
	verifier, challenge, err := newPKCE()
	if err != nil {
		return errorResult("PKCE_GENERATION_FAILED", err.Error())
	}
	scopes := req.GetStringSlice("scopes", []string{"user.info.basic"})
	if len(scopes) == 0 {
		scopes = []string{"user.info.basic"}
	}
	r.pkceMu.Lock()
	r.verifier[state] = verifier
	r.pkceMu.Unlock()
	if err := r.store.SavePKCE(state, verifier); err != nil {
		return errorResult("PKCE_STORE_FAILED", err.Error())
	}

	values := url.Values{
		"client_key":            []string{r.cfg.ClientKey},
		"redirect_uri":          []string{r.cfg.RedirectURI},
		"scope":                 []string{strings.Join(scopes, ",")},
		"state":                 []string{state},
		"code_challenge":        []string{challenge},
		"code_challenge_method": []string{"S256"},
		"response_type":         []string{"code"},
	}
	return okResult(map[string]any{
		"authorization_url": r.cfg.AuthBaseURL + "?" + values.Encode(),
		"redirect_uri":      r.cfg.RedirectURI,
		"state":             state,
		"scopes":            scopes,
		"instructions": []string{
			"Open authorization_url in your browser.",
			"Log in to TikTok and authorize the app.",
			"Copy the code and state from the redirect URL.",
			"Call tiktok_exchange_code with the code and state.",
		},
	})
}

func (r *Runtime) exchangeCodeHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	code, err := req.RequireString("code")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	state, err := req.RequireString("state")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	r.pkceMu.Lock()
	verifier := r.verifier[state]
	delete(r.verifier, state)
	r.pkceMu.Unlock()
	if verifier == "" {
		persisted, err := r.store.TakePKCE(state)
		if err != nil {
			return errorResult("PKCE_LOAD_FAILED", err.Error())
		}
		verifier = persisted
	}
	if verifier == "" {
		return errorResult("CODE_VERIFIER_NOT_FOUND", "No PKCE verifier found for state. Restart OAuth with tiktok_oauth_init.")
	}
	if r.cfg.ClientKey == "" {
		return errorResult("MISSING_CLIENT_KEY", "TIKTOK_CLIENT_KEY environment variable is not set.")
	}
	if r.cfg.ClientSecret == "" {
		return errorResult("MISSING_CLIENT_SECRET", "TIKTOK_CLIENT_SECRET environment variable is not set.")
	}
	tokens, err := r.client.ExchangeCode(ctx, r.cfg.ClientKey, r.cfg.ClientSecret, code, r.cfg.RedirectURI, verifier)
	if err != nil {
		return errorResult("CODE_EXCHANGE_FAILED", err.Error())
	}
	if err := r.store.Save(tokens, r.cfg.ClientKey); err != nil {
		return errorResult("TOKEN_STORE_FAILED", err.Error())
	}
	return okResult(map[string]any{
		"message":    "Authentication successful. Tokens stored locally.",
		"open_id":    tokens.OpenID,
		"scope":      tokens.Scope,
		"expires_in": tokens.ExpiresIn,
		"token_file": r.store.Path(),
	})
}

func (r *Runtime) refreshTokenHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	tokens, err := r.store.Load()
	if err != nil {
		return errorResult("TOKEN_LOAD_FAILED", err.Error())
	}
	if tokens == nil || tokens.RefreshToken == "" {
		return errorResult("NO_REFRESH_TOKEN", "No refresh token found. Authenticate with tiktok_oauth_init first.")
	}
	if r.cfg.ClientKey == "" {
		return errorResult("MISSING_CLIENT_KEY", "TIKTOK_CLIENT_KEY environment variable is not set.")
	}
	if r.cfg.ClientSecret == "" {
		return errorResult("MISSING_CLIENT_SECRET", "TIKTOK_CLIENT_SECRET environment variable is not set.")
	}
	newTokens, err := r.client.RefreshToken(ctx, r.cfg.ClientKey, r.cfg.ClientSecret, tokens.RefreshToken)
	if err != nil {
		return errorResult("TOKEN_REFRESH_FAILED", err.Error())
	}
	if newTokens.OpenID == "" {
		newTokens.OpenID = tokens.OpenID
	}
	if err := r.store.Save(newTokens, r.cfg.ClientKey); err != nil {
		return errorResult("TOKEN_STORE_FAILED", err.Error())
	}
	return okResult(map[string]any{"message": "Access token refreshed.", "expires_in": newTokens.ExpiresIn, "scope": newTokens.Scope})
}

func (r *Runtime) revokeTokenHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	tokens, err := r.store.Load()
	if err != nil {
		return errorResult("TOKEN_LOAD_FAILED", err.Error())
	}
	if tokens != nil && tokens.AccessToken != "" {
		if r.cfg.ClientKey == "" || r.cfg.ClientSecret == "" {
			_ = r.store.Delete()
			return okResult(map[string]any{"message": "Local tokens deleted. Remote revocation requires TIKTOK_CLIENT_KEY and TIKTOK_CLIENT_SECRET."})
		}
		if err := r.client.RevokeToken(ctx, r.cfg.ClientKey, r.cfg.ClientSecret, tokens.AccessToken); err != nil {
			_ = r.store.Delete()
			return okResult(map[string]any{"message": "Local tokens deleted. Remote revocation may have failed.", "remote_error": redactSecrets(err.Error())})
		}
	}
	if err := r.store.Delete(); err != nil {
		return errorResult("TOKEN_DELETE_FAILED", err.Error())
	}
	return okResult(map[string]any{"message": "Tokens revoked and deleted."})
}

func (r *Runtime) tokenStatusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	tokens, err := r.store.Load()
	if err != nil {
		return errorResult("TOKEN_LOAD_FAILED", err.Error())
	}
	if tokens == nil {
		return okResult(map[string]any{"authenticated": false, "message": "No tokens found. Authenticate using tiktok_oauth_init.", "token_file": r.store.Path()})
	}
	now := time.Now()
	return okResult(map[string]any{
		"authenticated":        tokens.AccessToken != "",
		"open_id":              tokens.OpenID,
		"scope":                tokens.Scope,
		"is_expired":           tokens.Expired(now),
		"expires_at":           time.Unix(tokens.ExpiresAt, 0).UTC().Format(time.RFC3339),
		"seconds_until_expiry": maxInt64(0, tokens.ExpiresAt-now.Unix()),
		"has_refresh_token":    tokens.RefreshToken != "",
		"token_file":           r.store.Path(),
	})
}

func (r *Runtime) loginGetUserInfoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	fields := req.GetStringSlice("fields", defaultUserFields())
	if len(fields) == 0 {
		fields = defaultUserFields()
	}
	query := url.Values{"fields": []string{strings.Join(fields, ",")}}
	payload, err := r.client.GetAPI(ctx, token.AccessToken, "/v2/user/info/", query)
	if err != nil {
		return errorResult("GET_USER_INFO_FAILED", err.Error())
	}
	return okResult(map[string]any{"user_info": payload["data"]})
}

func (r *Runtime) displayQueryVideosHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	videoIDs, err := req.RequireStringSlice("video_ids")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	if len(videoIDs) == 0 {
		return errorResult("INVALID_ARGUMENT", "video_ids must contain at least one TikTok video ID.")
	}
	fields := req.GetStringSlice("fields", defaultVideoFields())
	if len(fields) == 0 {
		fields = defaultVideoFields()
	}
	path := "/v2/video/query/?" + url.Values{"fields": []string{strings.Join(fields, ",")}}.Encode()
	payload, err := r.client.PostAPI(ctx, token.AccessToken, path, map[string]any{"filters": map[string]any{"video_ids": videoIDs}})
	if err != nil {
		return errorResult("VIDEO_QUERY_FAILED", err.Error())
	}
	return okResult(map[string]any{"response": payload})
}

func (r *Runtime) displayListVideosHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	fields := req.GetStringSlice("fields", defaultVideoFields())
	if len(fields) == 0 {
		fields = defaultVideoFields()
	}
	path := "/v2/video/list/?" + url.Values{"fields": []string{strings.Join(fields, ",")}}.Encode()
	body := map[string]any{"max_count": clampInt(req.GetInt("max_count", 10), 1, 20), "cursor": req.GetInt("cursor", 0)}
	payload, err := r.client.PostAPI(ctx, token.AccessToken, path, body)
	if err != nil {
		return errorResult("VIDEO_LIST_FAILED", err.Error())
	}
	return okResult(map[string]any{"response": payload})
}

func (r *Runtime) displayGetUserInfoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	fields := req.GetStringSlice("fields", defaultUserFields())
	if len(fields) == 0 {
		fields = defaultUserFields()
	}
	query := url.Values{"fields": []string{strings.Join(fields, ",")}}
	payload, err := r.client.GetAPI(ctx, token.AccessToken, "/v2/user/info/", query)
	if err != nil {
		return errorResult("GET_USER_INFO_FAILED", err.Error())
	}
	return okResult(map[string]any{"user_info": payload["data"]})
}

func (r *Runtime) postingCreatorInfoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return r.postAuthed(ctx, "/v2/post/publish/creator_info/query/", map[string]any{}, "GET_CREATOR_INFO_FAILED")
}

func (r *Runtime) postingPostVideoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	videoURL := strings.TrimSpace(req.GetString("video_url", ""))
	if videoURL == "" {
		if strings.TrimSpace(req.GetString("video_path", "")) != "" {
			return errorResult("NOT_IMPLEMENTED", "FILE_UPLOAD is not implemented yet. Use video_url PULL_FROM_URL.")
		}
		return errorResult("INVALID_ARGUMENT", "video_url is required for the current Go implementation.")
	}
	title, err := req.RequireString("title")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	privacyLevel, err := req.RequireString("privacy_level")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	path := "/v2/post/publish/video/init/"
	postMode := req.GetString("post_mode", "DIRECT_POST")
	if postMode == "MEDIA_UPLOAD" {
		path = "/v2/post/publish/inbox/video/init/"
	}
	body := map[string]any{
		"post_info": map[string]any{
			"title":           title,
			"privacy_level":   privacyLevel,
			"disable_duet":    req.GetBool("disable_duet", false),
			"disable_comment": req.GetBool("disable_comment", false),
			"disable_stitch":  req.GetBool("disable_stitch", false),
		},
		"source_info": map[string]any{"source": "PULL_FROM_URL", "video_url": videoURL},
	}
	return r.postAuthed(ctx, path, body, "POST_VIDEO_FAILED")
}

func (r *Runtime) postingPostImagesHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	title, err := req.RequireString("title")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	privacyLevel, err := req.RequireString("privacy_level")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	imageURLs, err := req.RequireStringSlice("image_urls")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	if len(imageURLs) == 0 || len(imageURLs) > 35 {
		return errorResult("INVALID_ARGUMENT", "image_urls must contain 1-35 URLs.")
	}
	postInfo := map[string]any{
		"title":           title,
		"privacy_level":   privacyLevel,
		"disable_comment": req.GetBool("disable_comment", false),
		"auto_add_music":  true,
	}
	if description := strings.TrimSpace(req.GetString("description", "")); description != "" {
		postInfo["description"] = description
	}
	body := map[string]any{
		"post_info": postInfo,
		"source_info": map[string]any{
			"source":            "PULL_FROM_URL",
			"photo_cover_index": clampInt(req.GetInt("photo_cover_index", 1), 1, len(imageURLs)),
			"photo_images":      imageURLs,
		},
		"post_mode":  req.GetString("post_mode", "DIRECT_POST"),
		"media_type": "PHOTO",
	}
	return r.postAuthed(ctx, "/v2/post/publish/content/init/", body, "POST_IMAGES_FAILED")
}

func (r *Runtime) postingCheckStatusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	publishID, err := req.RequireString("publish_id")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	return r.postAuthed(ctx, "/v2/post/publish/status/fetch/", map[string]any{"publish_id": publishID}, "CHECK_STATUS_FAILED")
}

func (r *Runtime) postingWaitForPostHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	publishID, err := req.RequireString("publish_id")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	timeout := time.Duration(clampInt(req.GetInt("timeout_seconds", 120), 10, 600)) * time.Second
	interval := time.Duration(clampInt(req.GetInt("poll_interval_seconds", 5), 3, 30)) * time.Second
	deadline := time.Now().Add(timeout)
	attempts := 0
	for time.Now().Before(deadline) {
		attempts++
		payload, err := r.client.PostAPI(ctx, token.AccessToken, "/v2/post/publish/status/fetch/", map[string]any{"publish_id": publishID})
		if err != nil {
			return errorResult("WAIT_FOR_POST_FAILED", err.Error())
		}
		data, _ := payload["data"].(map[string]any)
		status := fmt.Sprint(data["status"])
		if status == "PUBLISH_COMPLETE" || status == "FAILED" {
			return okResult(map[string]any{"publish_id": publishID, "status": status, "attempts": attempts, "response": payload})
		}
		select {
		case <-ctx.Done():
			return errorResult("WAIT_FOR_POST_CANCELLED", ctx.Err().Error())
		case <-time.After(minDuration(interval, time.Until(deadline))):
		}
	}
	return okResult(map[string]any{"publish_id": publishID, "status": "TIMEOUT", "attempts": attempts, "message": "Still processing. Call tiktok_posting_check_status to continue monitoring."})
}

func (r *Runtime) researchQueryHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sql, err := req.RequireString("sql")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	return r.postAuthed(ctx, "/v2/research/query/", map[string]any{"sql": sql}, "RESEARCH_QUERY_FAILED")
}

func (r *Runtime) researchQueryByHashtagHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	hashtag, err := req.RequireString("hashtag")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	days := clampInt(req.GetInt("days_ago", 7), 1, 90)
	limit := clampInt(req.GetInt("limit", 20), 1, 100)
	start, end := timeRangeForLastDays(days)
	sql := fmt.Sprintf("SELECT video_id, create_time, desc, author_unique_id, statistics_digg_count, statistics_play_count WHERE hashtags LIKE '%%%s%%' AND create_time >= %d AND create_time <= %d ORDER BY create_time DESC LIMIT %d", sqlEscape(strings.TrimPrefix(hashtag, "#")), start, end, limit)
	return r.postAuthed(ctx, "/v2/research/query/", map[string]any{"sql": sql}, "QUERY_BY_HASHTAG_FAILED")
}

func (r *Runtime) researchTopByEngagementHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	days := clampInt(req.GetInt("days_ago", 7), 1, 90)
	limit := clampInt(req.GetInt("limit", 20), 1, 100)
	start, end := timeRangeForLastDays(days)
	sql := fmt.Sprintf("SELECT video_id, create_time, desc, author_unique_id, statistics_digg_count, statistics_share_count, statistics_play_count WHERE create_time >= %d AND create_time <= %d ORDER BY (statistics_digg_count + statistics_share_count * 2) DESC LIMIT %d", start, end, limit)
	return r.postAuthed(ctx, "/v2/research/query/", map[string]any{"sql": sql}, "TOP_BY_ENGAGEMENT_FAILED")
}

func (r *Runtime) researchCountByHashtagHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	hashtag, err := req.RequireString("hashtag")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error())
	}
	days := clampInt(req.GetInt("days_ago", 7), 1, 90)
	start, end := timeRangeForLastDays(days)
	sql := fmt.Sprintf("SELECT COUNT(*) as count WHERE hashtags LIKE '%%%s%%' AND create_time >= %d AND create_time <= %d", sqlEscape(strings.TrimPrefix(hashtag, "#")), start, end)
	return r.postAuthed(ctx, "/v2/research/aggregate/", map[string]any{"sql": sql}, "COUNT_BY_HASHTAG_FAILED")
}

func (r *Runtime) postAuthed(ctx context.Context, path string, body any, errCode string) (*mcp.CallToolResult, error) {
	token, errResult, err := r.requireValidToken()
	if err != nil || errResult != nil {
		return errResult, err
	}
	payload, err := r.client.PostAPI(ctx, token.AccessToken, path, body)
	if err != nil {
		return errorResult(errCode, err.Error())
	}
	return okResult(map[string]any{"response": payload})
}

func (r *Runtime) requireValidToken() (*StoredTokens, *mcp.CallToolResult, error) {
	tokens, err := r.store.Load()
	if err != nil {
		result, resultErr := errorResult("TOKEN_LOAD_FAILED", err.Error())
		return nil, result, resultErr
	}
	if tokens == nil || tokens.AccessToken == "" {
		result, resultErr := errorResult("NOT_AUTHENTICATED", "No access token found. Authenticate using tiktok_oauth_init and tiktok_exchange_code first.")
		return nil, result, resultErr
	}
	if tokens.Expired(time.Now()) {
		result, resultErr := errorResult("TOKEN_EXPIRED", "Access token has expired. Refresh using tiktok_refresh_token.")
		return nil, result, resultErr
	}
	return tokens, nil, nil
}

func clampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func defaultUserFields() []string {
	return []string{"open_id", "display_name", "avatar_url", "profile_deep_link", "bio_description", "is_verified", "username", "follower_count", "following_count", "likes_count", "video_count"}
}

func defaultVideoFields() []string {
	return []string{"id", "create_time", "cover_image_url", "share_url", "video_description", "duration", "height", "width", "title", "embed_link", "like_count", "comment_count", "share_count", "view_count"}
}

func timeRangeForLastDays(days int) (int64, int64) {
	end := time.Now().Unix()
	start := time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	return start, end
}

func sqlEscape(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}
