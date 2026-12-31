# ⚔️ CodeQuest 4.0 Pro — Python Esports & Training Matrix

![Go](https://img.shields.io/badge/Go-net%2Fhttp%20%2B%20WebSocket-00F2FE?style=for-the-badge&logo=go&logoColor=black)
![Python](https://img.shields.io/badge/Python-Pyodide%20WebAssembly-FF6B00?style=for-the-badge&logo=python&logoColor=white)
![License](https://img.shields.io/badge/License-MIT-4ADE80?style=for-the-badge)

Nền tảng học **Python tương tác** và **Đấu trường đối kháng 1v1 – 5v5 thời gian thực** theo phong cách **Cyber Esports HUD 4.0** (Cyan `#00f2fe` • Orange `#ff6b00` • Rose `#fb7185`), xây dựng bằng **Go (`net/http` + `gorilla/websocket`)**, lưu trữ bền vững nguyên tử và tích hợp **Pyodide WebAssembly**.

## ✨ Nâng cấp nổi bật trong bản 4.0 Pro

1. **Giữ trọn đồ họa & bảng màu CodeQuest 4.0 HUD, đồng bộ toàn hệ thống**:
   - Đồng bộ bảng màu Cyber Esports (`#030611`, `#00f2fe`, `#ff6b00`, `#fb7185`, font `Orbitron` + `Plus Jakarta Sans`) cho cả **Đăng nhập, Đăng ký, Bảng xếp hạng, Hồ sơ chiến binh và Admin Console**.
   - Tách CSS & Sidebar Command Deck 4.0 dùng chung (`static/app.css`, `templates/partials/sidebar.html`), giảm lặp mã nguồn và bổ sung menu trượt responsive trên điện thoại.
   - Xóa bỏ lỗi 404 `/static/logo.jpg` và lỗi đăng xuất không xóa session server.
2. **Đấu Trường 1v1 / 2v2 / 3v3 / 5v5 Đội Xanh vs Đội Đỏ + Chống Gian Lận (`arena_hub.go`)**:
   - Giữ nguyên 4 chế độ **Solo Đỉnh Cao (1v1), Song Đấu (2v2), Tam Hùng (3v3), Đại Chiến (5v5)** kèm **Luyện Solo Ngay** và **Tạo Phòng Riêng bằng mã mời 6 ký tự**.
   - **Anti-Cheat phía Server**: KHÔNG gửi `ans` hay `exp` về client trước khi kết thúc lượt; server đo tốc độ trả lời thật; xáo trộn 30+ câu hỏi & xáo trộn vị trí 4 đáp án mỗi lượt; mở đáp án & giải thích sau mỗi vòng + thưởng chuỗi Streak & cập nhật Elo thật.
3. **3 Bài Học • 9 Cột Mốc EXP + Python Sandbox & 10 Bài Code Lab (Pyodide)**:
   - Chạy code Python 3.12 trực tiếp ngay trên trình duyệt (Pyodide WebAssembly) trong nút **🐍 Chạy Code Python** ở Kho Bài Học và trang **Code Lab (`/lesson`)** chấm test-case tự động.
   - Giữ nguyên 100% đồ họa **3 Bản Đồ 4.0**: Map 1 Diệt Quái Cú Pháp 4.0 (4 cảnh / 4 nhân vật / 20 Quái & Boss SVG), Map 2 Ma Trận Thẻ Bài 3D Hologram, Map 3 Gỡ Bom Hạt Nhân 4.0 Plasma & Tia Laser.
4. **Lưu trữ bền vững nguyên tử (`storage.go`) & Admin Command Console 4.0**:
   - Tự động lưu nguyên tử ra `data/codequest_db.json` (tài khoản, session `HttpOnly`, Elo, EXP, 9 cột mốc, lịch sử đấu, lịch sử hoạt động Online/Offline và ngân hàng 30+ câu hỏi).
   - Admin Console 4 tab: Giám sát Online/Offline + Nhật ký hoạt động + Đóng phòng Live, Quản lý Tài khoản, CRUD Ngân hàng câu hỏi và Lịch sử Trận đấu.

## 🚀 Cách chạy & kiểm thử

```bash
go run .          # Chạy tại http://localhost:8080
go test -v ./...  # Chạy kiểm thử tự động
```

- **Tài khoản mẫu**: `chienbinh` / `123456`
- **Quản trị Admin**: `admin` / `admin@2026`
