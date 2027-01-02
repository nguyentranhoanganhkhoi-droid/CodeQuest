package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type TemplateData struct {
	Title          string
	ActiveNav      string
	Username       string
	IsLoggedIn     bool
	IsAdmin        bool
	User           *User
	Users          []User
	CodeUsers      []User
	Matches        []MatchRecord
	CodeDuels      []CodeDuelRecord
	UserRank       int
	UserCodeRank   int
	PendingFriends int
	PendingInvites int
	Error          string
	FormUsername   string
}

var templateFuncs = template.FuncMap{
	"add": func(a, b int) int { return a + b },
	"pct": func(a, b int) int {
		if b <= 0 {
			return 0
		}
		v := (a * 100) / b
		if v > 100 {
			return 100
		}
		return v
	},
	"winRate": func(wins, total int) int {
		if total <= 0 {
			return 0
		}
		return (wins * 100) / total
	},
	"tierName": func(elo int) string {
		switch {
		case elo >= 1400:
			return "Cao Thủ"
		case elo >= 1200:
			return "Kim Cương"
		case elo >= 1100:
			return "Vàng"
		case elo >= 1050:
			return "Bạc"
		default:
			return "Đồng"
		}
	},
	"tierClass": func(elo int) string {
		switch {
		case elo >= 1400:
			return "tier-master"
		case elo >= 1200:
			return "tier-diamond"
		case elo >= 1100:
			return "tier-gold"
		case elo >= 1050:
			return "tier-silver"
		default:
			return "tier-bronze"
		}
	},
	"tierIcon": func(elo int) string {
		switch {
		case elo >= 1400:
			return "👑"
		case elo >= 1200:
			return "💎"
		case elo >= 1100:
			return "🥇"
		case elo >= 1050:
			return "🥈"
		default:
			return "🥉"
		}
	},
	"countMilestones": func(m map[string]bool) int { return len(m) },
	"countMaps":       func(m map[int]int) int { return len(m) },
	"countChallenges": func(m map[string]bool) int { return len(m) },
	"hasMilestone": func(m map[string]bool, id string) bool {
		if m == nil {
			return false
		}
		return m[id]
	},
}

func getSessionUsername(r *http.Request) string {
	cookie, err := r.Cookie("session_token")
	if err != nil {
		return ""
	}
	return GlobalStore.GetSessionUsername(cookie.Value)
}

func buildBaseData(r *http.Request, activeNav, title string) TemplateData {
	username := getSessionUsername(r)
	td := TemplateData{
		Title:      title,
		ActiveNav:  activeNav,
		Username:   username,
		IsLoggedIn: username != "",
	}
	if username != "" {
		if u, ok := GlobalStore.GetUser(username); ok {
			u.Password = ""
			td.User = &u
			td.IsAdmin = u.IsAdmin
			td.PendingFriends = len(u.FriendRequestsIn)
			td.PendingInvites = len(u.RoomInvites)
		}
	}
	return td
}

func renderTemplate(w http.ResponseWriter, tmplFile string, data TemplateData) {
	files := []string{filepath.Join("templates", tmplFile)}
	partialPath := filepath.Join("templates", "partials", "sidebar.html")
	if fileExists(partialPath) && tmplFile != "login.html" && tmplFile != "register.html" {
		files = append(files, partialPath)
	}
	tmpl, err := template.New(filepath.Base(tmplFile)).Funcs(templateFuncs).ParseFiles(files...)
	if err != nil {
		log.Printf("[Template Error] %s: %v\n", tmplFile, err)
		http.Error(w, "Lỗi nạp giao diện: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.Execute(w, data); err != nil {
		log.Printf("[Template Exec Error] %s: %v\n", tmplFile, err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func requireAdmin(r *http.Request) (User, bool) {
	username := getSessionUsername(r)
	if username == "" {
		return User{}, false
	}
	u, ok := GlobalStore.GetUser(username)
	if !ok || !u.IsAdmin {
		return User{}, false
	}
	return u, true
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func startAutoOfflineChecker() {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			GlobalStore.CheckOfflinePlayers()
		}
	}()
}

// ==================== PAGE HANDLERS ====================

func homeHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := buildBaseData(r, "home", "CodeQuest 4.0 - Đấu Trường Lập Trình Đối Kháng")
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Đang xem Trang chủ", "Đang Online")
	}
	renderTemplate(w, "home.html", data)
}

func coursesHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "courses", "Kho Bài Học Python 4.0 - CodeQuest")
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Đang học 3 Bài • 9 Cột Mốc Python", "Đang học lý thuyết")
	}
	renderTemplate(w, "courses.html", data)
}

func lessonHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "courses", "Python Code Lab - CodeQuest 4.0")
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Đang thực hành Python Code Lab", "Đang viết code")
	}
	renderTemplate(w, "lesson.html", data)
}

func arenaSelectHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "arena", "Thực Hành 3 Bản Đồ Công Nghệ 4.0 - CodeQuest")
	GlobalStore.TrackPlayer(data.Username, "Đang ở sảnh chọn 3 Bản Đồ 4.0", "Đang Online")
	renderTemplate(w, "arena_select.html", data)
}

func arenaBattleHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "arena", "Chiến Dịch Thực Hành 4.0 - CodeQuest")
	mapID := r.URL.Query().Get("map")
	if mapID == "" {
		mapID = "1"
	}
	GlobalStore.TrackPlayer(data.Username, "Vào thực hành Bản đồ Map "+mapID, "Đang giải đố")
	renderTemplate(w, "arena.html", data)
}

func speedDuelHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "speed_duel", "Đấu Trường Kiến Thức Python 4.0 - CodeQuest")
	GlobalStore.TrackPlayer(data.Username, "Vào Đấu Trường Kiến Thức Python", "Đang ở sảnh đấu trường")
	renderTemplate(w, "speed_duel.html", data)
}

func codePracticeHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "code_practice", "Luyện Viết Code Python & Phân Tích Từng Dòng - CodeQuest 4.0")
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Đang Luyện Code Python", "Đang giải bài code")
	}
	renderTemplate(w, "code_practice.html", data)
}

func codeDuelHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "code_duel", "Thi Đấu Code Solo 1v1 (15 Phút) - CodeQuest 4.0")
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Vào Đấu Trường Code Solo 1v1 (15p)", "Đang thi đấu code")
	}
	renderTemplate(w, "code_duel.html", data)
}

func friendsHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "friends", "Bạn Bè & Lời Mời Phòng - CodeQuest 4.0")
	if !data.IsLoggedIn {
		http.Redirect(w, r, "/login?next=/friends", http.StatusSeeOther)
		return
	}
	GlobalStore.TrackPlayer(data.Username, "Đang quản lý danh sách Bạn bè", "Đang Online")
	renderTemplate(w, "friends.html", data)
}

func leaderboardHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "leaderboard", "Bảng Vinh Danh Elo - CodeQuest 4.0")
	users := GlobalStore.GetLeaderboard()
	codeUsers := GlobalStore.GetCodeLeaderboard()
	data.Users = users
	data.CodeUsers = codeUsers
	for i, u := range users {
		if u.Username == data.Username {
			data.UserRank = i + 1
			break
		}
	}
	for i, u := range codeUsers {
		if u.Username == data.Username {
			data.UserCodeRank = i + 1
			break
		}
	}
	if data.Username != "" {
		GlobalStore.TrackPlayer(data.Username, "Đang xem Bảng xếp hạng Elo", "Đang Online")
	}
	renderTemplate(w, "leaderboard.html", data)
}

func profileHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "profile", "Hồ Sơ Chiến Binh - CodeQuest 4.0")
	if !data.IsLoggedIn {
		http.Redirect(w, r, "/login?next=/profile", http.StatusSeeOther)
		return
	}
	users := GlobalStore.GetLeaderboard()
	for i, u := range users {
		if u.Username == data.Username {
			data.UserRank = i + 1
			break
		}
	}
	data.Matches = GlobalStore.GetUserMatches(data.Username, 15)
	data.CodeDuels = GlobalStore.GetUserCodeDuels(data.Username, 15)
	renderTemplate(w, "profile.html", data)
}

func adminPageHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	data := buildBaseData(r, "admin", "Trung Tâm Quản Trị Admin - CodeQuest 4.0")
	renderTemplate(w, "admin.html", data)
}

// ==================== AUTH HANDLERS ====================

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if getSessionUsername(r) != "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		renderTemplate(w, "register.html", TemplateData{Title: "Đăng Ký - CodeQuest 4.0"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirm := r.FormValue("confirm_password")

	if err := GlobalStore.RegisterUser(username, password, confirm); err != nil {
		renderTemplate(w, "register.html", TemplateData{
			Title:        "Đăng Ký - CodeQuest 4.0",
			Error:        err.Error(),
			FormUsername: username,
		})
		return
	}

	token, exp := GlobalStore.CreateSession(username)
	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    token,
		Expires:  exp,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	GlobalStore.TrackPlayer(username, "Vừa đăng ký tài khoản mới", "Đang Online")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if getSessionUsername(r) != "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		renderTemplate(w, "login.html", TemplateData{Title: "Đăng Nhập - CodeQuest 4.0"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	user, err := GlobalStore.Authenticate(username, password)
	if err != nil {
		renderTemplate(w, "login.html", TemplateData{
			Title:        "Đăng Nhập - CodeQuest 4.0",
			Error:        err.Error(),
			FormUsername: username,
		})
		return
	}

	token, exp := GlobalStore.CreateSession(user.Username)
	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    token,
		Expires:  exp,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	if user.IsAdmin {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	GlobalStore.TrackPlayer(user.Username, "Vừa đăng nhập vào hệ thống", "Đang Online")

	nextURL := r.URL.Query().Get("next")
	if strings.HasPrefix(nextURL, "/") && !strings.HasPrefix(nextURL, "//") {
		http.Redirect(w, r, nextURL, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("session_token"); err == nil {
		username := GlobalStore.GetSessionUsername(cookie.Value)
		GlobalStore.DeleteSession(cookie.Value)
		if username != "" && username != "admin" {
			GlobalStore.TrackPlayerExit(username, "Chủ động bấm Đăng xuất khỏi tài khoản")
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// ==================== API HANDLERS ====================

func trackActivityHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		return
	}
	var req struct {
		Username string `json:"username"`
		Action   string `json:"action"`
		Status   string `json:"status"`
		IsExit   bool   `json:"isExit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
		u := getSessionUsername(r)
		if u == "" {
			u = req.Username
		}
		if u != "" {
			if req.IsExit {
				GlobalStore.TrackPlayerExit(u, req.Action)
			} else {
				GlobalStore.TrackPlayer(u, req.Action, req.Status)
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

func apiProgressMilestoneHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	var req struct {
		MilestoneID string `json:"milestoneId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid payload"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	exp, elo, isNew := GlobalStore.CompleteMilestone(username, req.MilestoneID)
	GlobalStore.TrackPlayer(username, "Hoàn thành Cột mốc "+req.MilestoneID, "Nhận +100 EXP ✓")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"saved": true, "isNew": isNew, "exp": exp, "newElo": elo,
	})
}

func apiProgressMapHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	var req struct {
		MapID int `json:"mapId"`
		Score int `json:"score"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid payload"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	newElo, isNew := GlobalStore.CompleteMap(username, req.MapID, req.Score)
	GlobalStore.TrackPlayer(username, fmt.Sprintf("Hoàn thành Bản đồ Map %d (%d điểm)", req.MapID, req.Score), "Chiến thắng 🏆")
	writeJSON(w, http.StatusOK, map[string]interface{}{"saved": true, "isNew": isNew, "newElo": newElo})
}

func apiProgressChallengeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	var req struct {
		ChallengeID string `json:"challengeId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid payload"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	newElo, isNew := GlobalStore.SolveChallenge(username, req.ChallengeID)
	GlobalStore.TrackPlayer(username, "AC bài code Python "+req.ChallengeID, "Pyodide AC ✓")
	writeJSON(w, http.StatusOK, map[string]interface{}{"saved": true, "isNew": isNew, "newElo": newElo})
}

func apiHistoryHandler(w http.ResponseWriter, r *http.Request) {
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": false, "items": []PracticeRecord{}})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": true, "items": GlobalStore.GetPracticeHistory(username)})
	case http.MethodPost:
		var rec PracticeRecord
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid payload"})
			return
		}
		GlobalStore.SavePracticeRecord(username, rec)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodDelete:
		GlobalStore.ClearPracticeHistory(username)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
	}
}

func apiChangePasswordHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Vui lòng đăng nhập"})
		return
	}
	var req struct {
		OldPassword     string `json:"oldPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ"})
		return
	}
	if err := GlobalStore.ChangePassword(username, req.OldPassword, req.NewPassword, req.ConfirmPassword); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Đổi mật khẩu thành công!"})
}

// ==================== FRIENDS, ROOMS & CODE PROBLEMS APIs ====================

func apiFriendsHandler(w http.ResponseWriter, r *http.Request) {
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Vui lòng đăng nhập để dùng tính năng Kết bạn."})
		return
	}
	friends, incoming, outgoing, invites := GlobalStore.GetFriendsOverview(username)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"friends":  friends,
		"incoming": incoming,
		"outgoing": outgoing,
		"invites":  invites,
	})
}

func apiFriendsSearchHandler(w http.ResponseWriter, r *http.Request) {
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Vui lòng đăng nhập."})
		return
	}
	q := r.URL.Query().Get("q")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"users": GlobalStore.SearchUsersForFriend(username, q),
	})
}

func apiFriendsActionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Vui lòng đăng nhập."})
		return
	}
	var req struct {
		Action   string `json:"action"` // "request", "accept", "reject", "remove", "invite_room", "dismiss_invite"
		Target   string `json:"target"`
		RoomType string `json:"roomType"`
		RoomCode string `json:"roomCode"`
		Mode     string `json:"mode"`
		InviteID string `json:"inviteId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ."})
		return
	}
	var err error
	switch req.Action {
	case "request":
		err = GlobalStore.SendFriendRequest(username, req.Target)
	case "accept":
		err = GlobalStore.RespondFriendRequest(username, req.Target, true)
	case "reject":
		err = GlobalStore.RespondFriendRequest(username, req.Target, false)
	case "remove":
		err = GlobalStore.RemoveFriend(username, req.Target)
	case "invite_room":
		err = GlobalStore.SendRoomInvite(username, req.Target, req.RoomType, req.RoomCode, req.Mode)
	case "dismiss_invite":
		GlobalStore.DismissRoomInvite(username, req.InviteID)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Hành động không hỗ trợ."})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func apiCodeProblemsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"problems": DefaultCodeProblems(),
	})
}

func apiCodeDuelRoomsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"rooms": GlobalCodeDuelHub.ListPublicRooms(),
	})
}

func apiQuizRoomsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"rooms": GlobalArenaHub.ListActiveRooms(),
	})
}

// ==================== ADMIN APIs ====================

func adminDataHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối!"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"activities":     GlobalStore.ListActivities(),
		"rooms":          GlobalArenaHub.ListActiveRooms(),
		"totalUsers":     len(GlobalStore.GetLeaderboard()),
		"totalQuestions": len(GlobalStore.ListQuestions("all")),
		"matches":        GlobalStore.GetRecentMatches(25),
		"codeDuels":      GlobalStore.GetRecentCodeDuels(25),
	})
}

func adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối!"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]interface{}{"users": GlobalStore.GetLeaderboard()})
	case http.MethodPost:
		var req struct {
			Action   string `json:"action"`
			Username string `json:"username"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid payload"})
			return
		}
		var err error
		switch req.Action {
		case "reset_score":
			err = GlobalStore.AdminResetUserScore(req.Username)
		case "toggle_admin":
			err = GlobalStore.AdminToggleRole(req.Username)
		case "delete":
			err = GlobalStore.AdminDeleteUser(req.Username)
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unsupported action"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func adminQuestionsHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối!"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		topic := r.URL.Query().Get("topic")
		writeJSON(w, http.StatusOK, map[string]interface{}{"questions": GlobalStore.ListQuestions(topic)})
	case http.MethodPost:
		var q QuestionItem
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu câu hỏi không hợp lệ"})
			return
		}
		if q.ID > 0 {
			if err := GlobalStore.UpdateQuestion(q); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "question": q})
			return
		}
		created, err := GlobalStore.AddQuestion(q)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "question": created})
	case http.MethodDelete:
		id, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ID không hợp lệ"})
			return
		}
		if err := GlobalStore.DeleteQuestion(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func adminCloseRoomHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối!"})
		return
	}
	var req struct {
		RoomID string `json:"roomId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thiếu mã phòng"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"closed": GlobalArenaHub.ForceCloseRoom(req.RoomID)})
}

func main() {
	dbPath := os.Getenv("PYARENA_DB")
	if dbPath == "" {
		dbPath = filepath.Join("data", "codequest_db.json")
	}
	if err := InitStore(dbPath); err != nil {
		log.Fatalf("Không thể khởi tạo cơ sở dữ liệu %s: %v", dbPath, err)
	}

	go GlobalArenaHub.Run()
	startAutoOfflineChecker()

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// Pages
	mux.HandleFunc("/", homeHandler)
	mux.HandleFunc("/courses", coursesHandler)
	mux.HandleFunc("/lesson", lessonHandler)
	mux.HandleFunc("/code-practice", codePracticeHandler)
	mux.HandleFunc("/code-duel", codeDuelHandler)
	mux.HandleFunc("/friends", friendsHandler)
	mux.HandleFunc("/arena", arenaSelectHandler)
	mux.HandleFunc("/arena/battle", arenaBattleHandler)
	mux.HandleFunc("/arena/speed-duel", speedDuelHandler)
	mux.HandleFunc("/leaderboard", leaderboardHandler)
	mux.HandleFunc("/profile", profileHandler)
	mux.HandleFunc("/admin", adminPageHandler)

	// Auth
	mux.HandleFunc("/login", loginHandler)
	mux.HandleFunc("/register", registerHandler)
	mux.HandleFunc("/logout", logoutHandler)

	// WebSocket Arenas
	mux.HandleFunc("/ws/arena", func(w http.ResponseWriter, r *http.Request) {
		username := getSessionUsername(r)
		if username == "" {
			username = fmt.Sprintf("Khách #%d", time.Now().UnixNano()%900+100)
		}
		ServeArenaWs(GlobalArenaHub, w, r, username)
	})
	mux.HandleFunc("/ws/code-duel", func(w http.ResponseWriter, r *http.Request) {
		username := getSessionUsername(r)
		if username == "" {
			g := strings.TrimSpace(r.URL.Query().Get("gname"))
			if g != "" && len([]rune(g)) <= 20 {
				username = g
			} else {
				username = fmt.Sprintf("Khách #%d", time.Now().UnixNano()%900+100)
			}
		}
		ServeCodeDuelWs(GlobalCodeDuelHub, w, r, username)
	})

	// Gameplay, Friends & User APIs
	mux.HandleFunc("/api/track-activity", trackActivityHandler)
	mux.HandleFunc("/api/progress/milestone", apiProgressMilestoneHandler)
	mux.HandleFunc("/api/progress/map", apiProgressMapHandler)
	mux.HandleFunc("/api/progress/challenge", apiProgressChallengeHandler)
	mux.HandleFunc("/api/history", apiHistoryHandler)
	mux.HandleFunc("/api/profile/password", apiChangePasswordHandler)
	mux.HandleFunc("/api/friends", apiFriendsHandler)
	mux.HandleFunc("/api/friends/search", apiFriendsSearchHandler)
	mux.HandleFunc("/api/friends/action", apiFriendsActionHandler)
	mux.HandleFunc("/api/code-problems", apiCodeProblemsHandler)
	mux.HandleFunc("/api/code-duel/rooms", apiCodeDuelRoomsHandler)
	mux.HandleFunc("/api/arena/rooms", apiQuizRoomsHandler)

	// Admin APIs
	mux.HandleFunc("/api/admin/active-players", adminDataHandler)
	mux.HandleFunc("/api/admin/users", adminUsersHandler)
	mux.HandleFunc("/api/admin/questions", adminQuestionsHandler)
	mux.HandleFunc("/api/admin/rooms/close", adminCloseRoomHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("🔥 CodeQuest 4.0 Pro đang chạy tại http://localhost:%s (DB: %s)\n", port, dbPath)
	if err := http.ListenAndServe(":"+port, securityHeadersMiddleware(mux)); err != nil {
		log.Fatal(err)
	}
}
