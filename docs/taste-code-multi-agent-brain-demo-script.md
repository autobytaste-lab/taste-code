# Kịch bản video demo Taste-Code Multi-Agent Brain

## Taste-Code Multi-Agent Brain chạy local trên cụm 5 Mac Studio M3 Ultra

### Thời lượng đề xuất

**5–7 phút**

### Phong cách

Hiện đại, kỹ thuật, có cảm giác “AI engineering command center”.

Nhấn mạnh các điểm:

- Chạy hoàn toàn local/private.
- Multi-agent thật sự, nhiều agent xử lý song song.
- Mỗi Mac Studio chạy một hoặc nhiều local model.
- Taste-Code Brain điều phối, chia việc, tổng hợp kết quả.
- Demo thực tế trên codebase/product.

---

## 1. Mở đầu — Hook

### Cảnh quay

- Cận cảnh 5 chiếc Mac Studio M3 Ultra đặt cạnh nhau.
- Đèn nguồn, dây mạng, màn hình dashboard.
- Terminal/log đang chạy model local.
- Giao diện Taste-Code đang mở.

### Voice-over

> “Điều gì xảy ra nếu một team AI software engineer không cần cloud, không cần gửi source code ra ngoài, mà vẫn có thể cùng nhau phân tích, lập kế hoạch, viết code, review và kiểm thử?”

> “Đây là Taste-Code Multi-Agent Brain — chạy hoàn toàn local trên cụm 5 Mac Studio M3 Ultra.”

### Text overlay

```text
Taste-Code Multi-Agent Brain
5x Mac Studio M3 Ultra
Local Models Only
Private Multi-Agent Software Development
```

---

## 2. Giới thiệu hệ thống

### Cảnh quay

- Wide shot toàn bộ setup.
- Màn hình hiển thị sơ đồ kiến trúc đơn giản:

```text
Taste-Code Brain
      |
------------------------------------------------
| Agent 1 | Agent 2 | Agent 3 | Agent 4 | Agent 5 |
| Mac 01  | Mac 02  | Mac 03  | Mac 04  | Mac 05  |
| Local   | Local   | Local   | Local   | Local   |
| Model   | Model   | Model   | Model   | Model   |
------------------------------------------------
```

### Voice-over

> “Trong demo này, chúng ta có 5 máy Mac Studio M3 Ultra. Mỗi máy chạy một model AI cục bộ, phục vụ một vai trò riêng trong quy trình phát triển phần mềm.”

> “Taste-Code Brain đóng vai trò điều phối trung tâm: nhận yêu cầu từ người dùng, chia nhỏ nhiệm vụ, giao cho từng agent, theo dõi tiến độ, hợp nhất kết quả và đưa ra quyết định cuối cùng.”

### Text overlay

```text
Brain: Orchestration Layer
Agents: Local AI Workers
Codebase: Stays Private
```

---

## 3. Vai trò của 5 agent

### Cảnh quay

Hiển thị dashboard hoặc slide mô tả từng agent. Có thể quay từng màn hình terminal tương ứng.

### Voice-over

> “Cụm agent trong demo gồm 5 vai trò chính.”

### Agent 1 — Product Planner

```text
Mac Studio 01
Role: Product Planner
Task: Hiểu yêu cầu, chia roadmap, xác định scope
Model: Local planning model
```

Voice-over:

> “Agent đầu tiên là Product Planner. Agent này đọc yêu cầu sản phẩm, phân tích mục tiêu, xác định luồng người dùng và chia nhỏ công việc.”

### Agent 2 — Codebase Analyst

```text
Mac Studio 02
Role: Codebase Analyst
Task: Đọc codebase, tìm module liên quan, map kiến trúc
Model: Local code reasoning model
```

Voice-over:

> “Agent thứ hai là Codebase Analyst. Nó quét codebase hiện tại, tìm các file liên quan, hiểu kiến trúc và xác định nơi cần thay đổi.”

### Agent 3 — Implementation Engineer

```text
Mac Studio 03
Role: Implementation Engineer
Task: Viết code, chỉnh sửa UI, backend, integration
Model: Local coding model
```

Voice-over:

> “Agent thứ ba là Implementation Engineer. Agent này thực hiện thay đổi code thực tế dựa trên kế hoạch đã được Brain phê duyệt.”

### Agent 4 — QA & Test Agent

```text
Mac Studio 04
Role: QA / Test Agent
Task: Viết test, chạy kiểm thử, phát hiện lỗi
Model: Local test/review model
```

Voice-over:

> “Agent thứ tư phụ trách kiểm thử. Nó chạy test, kiểm tra edge case, đọc log lỗi và đề xuất bản vá nếu cần.”

### Agent 5 — Reviewer & Release Agent

```text
Mac Studio 05
Role: Reviewer / Release Agent
Task: Review thay đổi, kiểm tra chất lượng, chuẩn bị release
Model: Local review model
```

Voice-over:

> “Agent cuối cùng đóng vai trò reviewer và release assistant. Nó kiểm tra chất lượng code, consistency, rủi ro và chuẩn bị tóm tắt thay đổi.”

---

## 4. Demo task thực tế

### Cảnh quay

Người demo nhập prompt vào Taste-Code.

### Prompt demo đề xuất

```text
Build a new “Team Brain Dashboard” screen that shows:
- active agents
- assigned task per agent
- current model running locally
- task status
- final merged result
Also add basic tests and prepare a summary for release.
```

Hoặc tiếng Việt:

```text
Tạo màn hình “Team Brain Dashboard” hiển thị:
- danh sách agent đang hoạt động
- nhiệm vụ được giao cho từng agent
- model local đang chạy
- trạng thái xử lý
- kết quả merge cuối cùng

Sau đó thêm test cơ bản và tạo release summary.
```

### Voice-over

> “Bây giờ, chúng ta sẽ yêu cầu Taste-Code xây dựng một tính năng mới: Team Brain Dashboard. Tính năng này hiển thị các agent đang hoạt động, model local đang chạy, nhiệm vụ của từng agent và trạng thái xử lý.”

> “Thay vì một model duy nhất làm tất cả, Brain sẽ chia task này cho nhiều agent chạy song song trên 5 máy local.”

---

## 5. Brain chia việc cho các agent

### Cảnh quay

- Dashboard hiển thị các agent được khởi tạo.
- Log terminal cho thấy task dispatch.
- Có thể dùng animation chia task.

### Voice-over

> “Taste-Code Brain phân tích yêu cầu, sau đó tự động chia thành nhiều lane công việc.”

### Text overlay

```text
Brain created 5 lanes:

1. Planning
2. Codebase Discovery
3. UI Implementation
4. Testing
5. Review & Release
```

### Voice-over tiếp

> “Product Planner xác định scope. Codebase Analyst tìm các component UI và state management liên quan. Implementation Agent bắt đầu chỉnh sửa code. QA Agent chuẩn bị test. Reviewer Agent theo dõi thay đổi và kiểm tra chất lượng tổng thể.”

---

## 6. Hiển thị các model local đang chạy

### Cảnh quay

- Terminal trên từng Mac hiển thị server model local.
- Ví dụ log Ollama, llama.cpp, MLX, vLLM hoặc runtime nội bộ.
- Dashboard ghi rõ không dùng cloud.

### Text overlay

```text
No cloud inference
No source code leaves the local network
All reasoning happens on local Apple Silicon
```

### Voice-over

> “Toàn bộ quá trình suy luận được thực hiện trên local model. Source code không rời khỏi mạng nội bộ. Đây là điểm quan trọng với các team cần bảo mật: enterprise, AI lab, quốc phòng, tài chính hoặc sản phẩm chưa công bố.”

---

## 7. Các agent làm việc song song

### Cảnh quay

Chia màn hình thành 5 ô:

- Mac 01: Planning output.
- Mac 02: Codebase map.
- Mac 03: File diff/code edit.
- Mac 04: Test run.
- Mac 05: Review notes.

### Voice-over

> “Điểm mạnh của multi-agent không chỉ là có nhiều model, mà là có nhiều vai trò chuyên biệt làm việc đồng thời.”

> “Trong khi agent implementation sửa giao diện, agent QA đã chuẩn bị test case. Trong lúc đó, reviewer kiểm tra rủi ro, còn codebase analyst tiếp tục tìm dependency hoặc file liên quan.”

### Text overlay

```text
Parallel AI Software Development
Planning + Coding + Testing + Review
```

---

## 8. Brain hợp nhất kết quả

### Cảnh quay

- Dashboard hiển thị agent completed.
- Brain merge changes.
- Terminal chạy git diff hoặc test.
- Giao diện mới được hot reload hoặc build.

### Voice-over

> “Sau khi các agent hoàn thành, Brain thu thập kết quả, so sánh thay đổi, xử lý xung đột nếu có, sau đó hợp nhất thành một bản cập nhật hoàn chỉnh.”

### Text overlay

```text
Agent outputs collected
Conflicts resolved
Changes merged
Tests executed
```

---

## 9. Demo tính năng sau khi build

### Cảnh quay

Mở app Taste-Code hoặc web UI, chuyển đến màn hình mới.

### Nội dung màn hình demo

```text
Team Brain Dashboard

Agent              Model              Task                  Status
Planner            Local Model A       Scope & roadmap        Done
Code Analyst       Local Model B       Codebase mapping       Done
Engineer           Local Model C       UI implementation      Done
QA Agent           Local Model D       Tests                  Passed
Reviewer           Local Model E       Release review         Approved
```

### Voice-over

> “Đây là màn hình Team Brain Dashboard vừa được tạo bởi chính cụm agent. Chúng ta có thể thấy từng agent, model local tương ứng, nhiệm vụ được giao và trạng thái xử lý.”

> “Tất cả được sinh ra, kiểm tra và review bởi các agent chạy trên hạ tầng local.”

---

## 10. Kiểm thử và review

### Cảnh quay

Terminal chạy:

```bash
flutter test
go test ./...
npm test
```

Tùy project thực tế.

### Voice-over

> “Taste-Code không chỉ viết code. Nó còn chạy kiểm thử, đọc lỗi, tự sửa nếu cần và tạo báo cáo cuối cùng.”

### Text overlay

```text
Tests passed
Review completed
Release summary generated
```

### Có thể hiển thị release summary

```text
Release Summary:
- Added Team Brain Dashboard
- Display active local agents
- Added status and task tracking
- Added basic UI tests
- Verified local-only multi-agent workflow
```

---

## 11. Điểm khác biệt sản phẩm

### Cảnh quay

Presenter nói trực tiếp trước camera, phía sau là cụm Mac Studio và dashboard.

### Lời thoại presenter

> “Điểm khác biệt của Taste-Code là nó không chỉ là một chatbot code assistant.”

> “Nó là một hệ thống điều phối AI software team. Một Brain trung tâm có thể giao việc cho nhiều agent, mỗi agent có vai trò riêng, model riêng và context riêng.”

> “Với cụm 5 Mac Studio M3 Ultra, chúng ta có thể chạy một AI development team hoàn toàn local — nhanh, riêng tư và có khả năng mở rộng.”

### Text overlay

```text
Not a chatbot.
A local AI engineering team.
```

---

## 12. Use case khách hàng

### Cảnh quay

Slide hoặc motion graphic.

### Voice-over

> “Mô hình này phù hợp cho các tổ chức cần tự động hóa phát triển phần mềm nhưng vẫn giữ dữ liệu trong nội bộ.”

### Text overlay

```text
Use cases:
- Enterprise software teams
- Secure codebases
- AI product labs
- Internal developer platforms
- Regulated industries
- Offline or air-gapped environments
```

---

## 13. Kết luận

### Cảnh quay

- Toàn cảnh cụm 5 Mac Studio.
- Dashboard Taste-Code hiển thị tất cả agent complete.
- Presenter nhìn camera.

### Lời thoại kết

> “Đây là Taste-Code Multi-Agent Brain chạy hoàn toàn local trên 5 Mac Studio M3 Ultra.”

> “Một Brain, nhiều agent, nhiều model cục bộ — cùng nhau lập kế hoạch, viết code, kiểm thử, review và chuẩn bị release.”

> “Taste-Code biến hạ tầng local của bạn thành một đội ngũ AI software engineering riêng tư.”

### Text cuối video

```text
Taste-Code Multi-Agent Brain

Local Models
Private Code
Parallel Agents
Software Delivery at AI Speed
```

---

## Shot list chi tiết

| Cảnh | Nội dung | Thời lượng |
|---|---|---:|
| 1 | Cận cảnh 5 Mac Studio | 10s |
| 2 | Dashboard Taste-Code | 15s |
| 3 | Sơ đồ Brain + 5 Agents | 25s |
| 4 | Giới thiệu role từng agent | 60s |
| 5 | Nhập prompt demo | 30s |
| 6 | Brain chia task | 40s |
| 7 | 5 agent chạy song song | 60s |
| 8 | Merge kết quả | 40s |
| 9 | Xem feature mới | 60s |
| 10 | Chạy test/review | 40s |
| 11 | Presenter tổng kết value proposition | 50s |
| 12 | Outro | 15s |

Tổng: khoảng **5–7 phút**.

---

## Kịch bản lời dẫn ngắn gọn để đọc liền mạch

> “Trong video này, chúng ta sẽ demo Taste-Code Multi-Agent Brain chạy hoàn toàn local trên cụm 5 Mac Studio M3 Ultra.”

> “Mỗi máy chạy một model AI cục bộ và đảm nhận một vai trò riêng trong quy trình phát triển phần mềm: lập kế hoạch, phân tích codebase, viết code, kiểm thử và review.”

> “Taste-Code Brain là tầng điều phối trung tâm. Nó nhận yêu cầu từ người dùng, chia nhỏ nhiệm vụ, giao cho từng agent, theo dõi tiến độ, hợp nhất kết quả và tạo bản release cuối cùng.”

> “Trong demo này, chúng ta yêu cầu hệ thống xây dựng một màn hình Team Brain Dashboard. Màn hình này hiển thị các agent đang hoạt động, nhiệm vụ của từng agent, model local đang chạy và trạng thái xử lý.”

> “Ngay sau khi nhận prompt, Brain chia task thành nhiều lane. Planner xác định scope. Codebase Analyst tìm các file liên quan. Implementation Agent chỉnh sửa giao diện. QA Agent chuẩn bị và chạy test. Reviewer Agent kiểm tra chất lượng và tạo release summary.”

> “Toàn bộ suy luận diễn ra trên local model. Source code không rời khỏi mạng nội bộ. Điều này đặc biệt quan trọng với các tổ chức cần bảo mật cao hoặc không thể sử dụng cloud inference.”

> “Sau khi các agent hoàn thành, Brain thu thập kết quả, xử lý xung đột, merge thay đổi và chạy kiểm thử.”

> “Đây là tính năng vừa được tạo ra: Team Brain Dashboard. Chúng ta có thể thấy từng agent, model local, nhiệm vụ và trạng thái hoàn thành.”

> “Taste-Code không chỉ là một chatbot hỗ trợ viết code. Nó là một AI engineering team chạy local: có Brain điều phối, có nhiều agent chuyên biệt, có kiểm thử, review và release workflow.”

> “Với 5 Mac Studio M3 Ultra, Taste-Code biến hạ tầng local thành một đội ngũ phát triển phần mềm AI riêng tư, mạnh mẽ và có khả năng mở rộng.”

> “Đây là Taste-Code Multi-Agent Brain: local models, private code, parallel agents, software delivery at AI speed.”

---

## Gợi ý prompt dùng ngay trong video

```text
Create a Team Brain Dashboard for Taste-Code.

Requirements:
- Show all active agents
- Show which local model each agent is using
- Show the assigned task for each agent
- Show status: pending, running, completed, failed
- Show final merged result
- Add basic tests
- Generate a release summary
```

---

## Gợi ý thông điệp marketing chính

```text
Taste-Code turns local Apple Silicon into a private AI software team.
```

Hoặc tiếng Việt:

```text
Taste-Code biến cụm Apple Silicon local thành một đội ngũ AI phát triển phần mềm riêng tư.
```
