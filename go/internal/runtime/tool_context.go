package runtime

import "context"

type toolContextKey string

const dangerouslyDisableSandboxContextKey toolContextKey = "dangerously_disable_sandbox"

func ContextWithDangerouslyDisableSandbox(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, dangerouslyDisableSandboxContextKey, true)
}

func DangerouslyDisableSandboxFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	value, _ := ctx.Value(dangerouslyDisableSandboxContextKey).(bool)
	return value
}
