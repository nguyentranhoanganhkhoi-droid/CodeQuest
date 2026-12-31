# ⚔️ PyArena — CodeColosseum v2.0

![Go](https://img.shields.io/badge/Go-net%2Fhttp%20%2B%20WebSocket-00ADD8?style=for-the-badge&logo=go&logoColor=white)
![Python](https://img.shields.io/badge/Python-Pyodide%20WebAssembly-3776AB?style=for-the-badge&logo=python&logoColor=white)
![License](https://img.shields.io/badge/License-MIT-green?style=for-the-badge)

Nền tảng học **Python tương tác** và **Đấu trường lập trình tốc độ thời gian thực** xây dựng bằng **Go (`net/http` + `gorilla/websocket`)**, lưu trữ dữ liệu bền vững nguyên tử và tích hợp **Pyodide WebAssembly** để chạy và chấm test-case Python trực tiếp trên trình duyệt.

---

## ✨ Tính năng nổi bật

| Nhóm tính năng | Chi tiết |
| :--- | :--- |
| **🐍 Học & Chạy Python Trực Tiếp** | 10 bài học từ Cơ bản → Kiến trúc chuẩn, tích hợp **Pyodide WebAssembly** chạy Python ngay trên trình duyệt kèm chấm test-case tự động. |
| **🗺️ 10 Bản Đồ Thực Hành** | Map 1 (Diệt Quái Cú Pháp — 20 câu không lặp), Map 2 (Memory Match Arcade), Map 3 (Defuse The Bomb — 20 dây không lặp), Map 4–10 (Python Coding Lab). |
| **⚔️ Đấu Trường Multiplayer Anti-Cheat** | Đa phòng song song (`1v1`, `Battle Royale` 8 người, `Solo`), tạo phòng riêng có mã mời 6 ký tự, xáo trộn câu hỏi & đáp án, tính tốc độ phía Server (không gửi đáp án về client trước khi hết lượt), chuỗi Streak, Chat & Rematch. |
| **🏆 Bảng Xếp Hạng & Hồ Sơ Elo** | Xếp hạng Top 3 Podium, cấp bậc Đồng → Cao Thủ, huy hiệu thành tích, lịch sử trận đấu, đồng bộ lịch sử câu hỏi sai để rút kinh nghiệm và đổi mật khẩu. |
| **🛡️ Admin Console** | Giám sát người chơi & phòng đấu live (có nút đóng phòng), quản lý tài khoản (Reset Elo / Cấp Admin / Xóa), CRUD Ngân hàng câu hỏi và xem lịch sử trận đấu. |
| **💾 Lưu trữ bền vững** | Tự động lưu nguyên tử ra `data/pyarena_db.json` (không cần cài đặt database ngoài), hỗ trợ Docker deploy 1 chạm. |

---

## 📁 Cấu trúc thư mục

```text
PyArena/
├── dang.go                     # Entry point, HTTP routes, auth, APIs & middleware
├── arena_hub.go                # Multi-room WebSocket engine & anti-cheat logic
├── storage.go                  # Persistent JSON store (atomic writes) & 30+ Python questions
├── app_test.go                 # Automated unit, template & WebSocket anti-cheat tests
├── go.mod / go.sum             # Go module dependencies
├── Dockerfile                  # Multi-stage Docker build
├── .github/workflows/ci.yml    # GitHub Actions CI (auto test & build)
├── static/
│   ├── app.css                 # Shared dark colosseum theme & mobile responsive layout
│   └── pyodide_runner.js       # Browser Python runner & test-case auto-grader
└── templates/
    ├── partials/sidebar.html   # Shared navigation sidebar
    ├── home.html               # Landing page & live platform stats
    ├── courses.html            # 10-lesson roadmap with progress tracking
    ├── lesson.html             # Interactive lessons + Pyodide playground
    ├── arena_select.html       # 10 practice maps + unified mistake history modal
    ├── arena.html              # Map 1-3 interactive games + Map 4-10 Coding Lab
    ├── speed_duel.html         # Multi-room lobby, live PvP arena & room chat
    ├── leaderboard.html        # Elo podium & searchable rankings
    ├── profile.html            # User profile, badges, match history & password settings
    ├── admin.html              # 4-tab Admin Console (Live, Users, Questions CRUD, Matches)
    ├── login.html              # Login page
    └── register.html           # Registration page
```

---

## 🚀 Hướng dẫn chạy cục bộ

### Yêu cầu
- Đã cài đặt [Go](https://go.dev/dl/) (khuyến nghị Go 1.23+)

### Chạy dự án
```bash
go run .
```
Mở trình duyệt tại: **http://localhost:8080**

### Chạy kiểm thử tự động
```bash
go test -v ./...
```

### Chạy bằng Docker
```bash
docker build -t pyarena .
docker run -p 8080:8080 -v pyarena_data:/app/data pyarena
```

---

## 🔐 Tài khoản mặc định (Demo)
- **Người chơi**: `chienbinh` / `123456`
- **Quản trị viên (Admin)**: `admin` / `admin@2026`

*(Khuyến nghị đổi mật khẩu Admin ngay khi triển khai thực tế.)*
