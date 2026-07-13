## Thiết lập Circuit Breakers cho Agent — Kế hoạch triển khai

### Phát hiện then chốt (quan trọng)
Codebase **đã có sẵn một circuit breaker** đầy đủ — `LoopBreaker` trong `go/internal/runtime/loop_breaker.go`, được wire vào turn loop tại `turn_runner.go:453`. Nó đã có soft intervention (steering prompt + bump sampling) và hard stop. **Tuy nhiên có 4 lỗ hổng** so với yêu cầu của bạn:

1. **Tắt hoàn toàn** — `Enabled` mặc định `false`, workspace này không có block `loop_breaker` trong settings.
2. **Chỉ phát hiện lặp *hành động công cụ*** — không phát hiện *"nội dung suy nghĩ" (assistant text/reasoning) lặp lại* như bạn yêu cầu ("hành động hoặc nội dung suy nghĩ").
3. **Gateway/Flutter path không wire breaker** — `conversation_bridge.go:94-101` chỉ set `maxIterations`+`permission`, không bao giờ thêm `WithLoopBreakerConfig`. Path Flutter hoàn toàn không được bảo vệ dù settings có bật.
4. Tin nhắn can thiệp hiện là **user role**; bạn muốn **system role** ("system prompt can thiệp").

### Lựa chọn đã chốt (từ câu trả lời của bạn)
- **(1)** Bật workspace này + đổi default trong code
- **(2)** Phát hiện cả hành động công cụ + nội dung suy nghĩ
- **(3)** Chèn tin nhắn can thiệp dạng system message

---

### Thay đổi (5 file Go + 1 file settings)

**1. `go/internal/runtime/loop_breaker.go`** — thêm phát hiện "thought" lặp
- Thêm method `ObserveThought(text string) *Intervention` — fingerprint assistant text/reasoning (lowercase, strip whitespace + punctuation, rút gọn token để chống noise nhỏ), track streak **độc lập** với streak của tool action. Dùng chung `RepeatThreshold`/`MaxInterventions`/escalation logic có sẵn.
- Thêm field `Intervention.RepeatKind` (`"tool"`/`"thought"`) và `RepeatSnippet` (preview nội dung text) để message can thiệp chính xác + telemetry rõ ràng.
- Cập nhật `interventionMessage()` để nhận tham số kind (giữ message tiếng Anh vì toàn bộ system prompt + codebase là tiếng Anh; câu tiếng Việt của bạn là requirement description, không phải literal string).

**2. `go/internal/runtime/turn_runner.go`** — observe thoughts + inject system message
- Sau `buildAssistantMessage` (~line 398) và **trước** `observeLoopBreaker` tool: gọi `observeLoopBreakerThought(assistantMsg)` để feed `assistantMsg.TextContent()` vào breaker.
- Đổi dòng 492 từ `types.NewUserText(...)` → `types.NewSystem([]{types.NewTextBlock(...)})` để can thiệp dưới dạng **system message transient**. (Wire layer `goai_vLLMBuildMessagesAndSystem:102-110` đã tự merge mọi system message vào system prompt — đúng nghĩa "system prompt can thiệp", vẫn transient/không persist.)

**3. `go/internal/runtime/constructor.go`** — bật default
- Trong constructor (sau line 48, sau khi apply opts): nếu `r.loopBreaker == nil` (caller không set), tự gắn breaker mặc định `LoopBreakerConfig{Enabled: true}` dùng `r.temperature`/`r.topP`. **Mọi entry point** (gateway/Flutter, TUI, sub-agent) đều được bảo vệ dù không config.
- Giữ `WithLoopBreakerConfig{Enabled:false}` để tắt tường minh vẫn hoạt động.

**4. `go/internal/config/types.go`** — default config field
- Trong `parseRuntimeLoopBreakerConfig` (line 2489): nếu key `enabled` vắng mặt, mặc định `true` (đồng bộ với default code). Giữ `omitempty` JSON tag.

**5. `go/internal/gateway/conversation_bridge.go`** — đóng lỗ hổng Flutter path
- Trong `StartSession` opts (line 94-101): append sampling + breaker options từ `b.cfg.FeatureConfig` (tương tự `runtimeSamplingOptions` ở tastecodeapp) để path gateway thừa hưởng config. Đây là fix lỗ hổng thực sự.

**6. `.tastecode/settings.json`** — bật workspace này
- Thêm block:
```json
"loop_breaker": {
  "enabled": true,
  "repeat_threshold": 3,
  "max_interventions": 2
}
```
(Threshold 3 theo yêu cầu "quá 3 hoặc 5 lần"; `max_interventions: 2` giữ escalation sẵn — 2 lần can thiệp mềm rồi hard stop.)

---

### Test
- **`loop_breaker_test.go`**: thêm `TestLoopBreakerObserveThought` (thought lặp → intervention; thought khác nhau → reset streak; tool + thought độc lập).
- **`loop_breaker_integration_test.go`**: thêm `TestLoopBreakerCatchesRepeatedThoughts` (provider emit cùng text delta nhiều lần, không tool → breaker can thiệp) và cập nhật test hiện tại assert message inject dạng **system role**.
- Cập nhật test `WithDefaults` hiện tại (line 24-27) vì default `Enabled` nay là `true`.
- Chạy `go test ./internal/runtime/... ./internal/gateway/...` để xác nhận.

---

### Ngoài phạm vi (có chủ đích)
- Không thêm role `developer` mới (codebase chỉ hỗ trợ system/user/assistant/tool; system message transient đã đủ và tương thích mọi provider).
- Không đổi `maxIterations` (đang `2147483647` trong workspace — đây là cap dự phòng, breaker là cơ chế chủ động).
- Không thêm UI Flutter mới (sự kiện `loop_breaker_intervention` đã có telemetry; outcome `"loop_breaker"` đã được UI xử lý).

### Thứ tự thực thi
1. `loop_breaker.go` (logic thought + Intervention fields)
2. `turn_runner.go` (wire thought observe + đổi system message)
3. Tests unit/integration (chạy xanh)
4. `constructor.go` (default on)
5. `config/types.go` (parse default)
6. `conversation_bridge.go` (đóng lỗ hổng gateway)
7. `.tastecode/settings.json` (workspace)
8. `go build ./... && go test ./...` full