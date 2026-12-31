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
	"sync"
	"time"
)

type PlayerActivity struct {
	Username      string `json:"username"`
	CurrentAction string `json:"currentAction"`
	LastActive    string `json:"lastActive"`
	Status        string `json:"status"`
}

type TemplateData struct {
	Title        string
	ActiveNav    string
	Username     string
	IsLoggedIn   bool
	IsAdmin      bool
	User         *User
	Users        []User
	Matches      []MatchRecord
	Stats        map[string]int
	Error        string
	Success      string
	FormUsername string
	UserRank     int
}

var (
	activeTracking = make(map[string]*PlayerActivity)
	trackLock      sync.Mutex
)

var templateFuncs = template.FuncMap{
	"add": func(a, b int) int { return a + b },
	"sub": func(a, b int) int { return a - b },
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
	"hasLesson": func(m map[int]bool, id int) bool {
		if m == nil {
			return false
		}
		return m[id]
	},
	"hasMap": func(m map[int]int, id int) bool {
		if m == nil {
			return false
		}
		_, ok := m[id]
		return ok
	},
	"mapBest": func(m map[int]int, id int) int {
		if m == nil {
			return 0
		}
		return m[id]
	},
	"countLessons": func(m map[int]bool) int {
		return len(m)
	},
	"countMaps": func(m map[int]int) int {
		return len(m)
	},
	"countChallenges": func(m map[string]bool) int {
		return len(m)
	},
	"hasChallenge": func(m map[string]bool, id string) bool {
		if m == nil {
			return false
		}
		return m[id]
	},
}

// ==================== HELPERS ====================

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
		}
	}
	return td
}

func renderTemplate(w http.ResponseWriter, tmplFile string, data TemplateData) {
	files := []string{
		filepath.Join("templates", tmplFile),
		filepath.Join("templates", "partials", "sidebar.html"),
	}
	// Auth pages don't use sidebar, parse single file if standalone
	if tmplFile == "login.html" || tmplFile == "register.html" {
		files = []string{filepath.Join("templates", tmplFile)}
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

func TrackPlayer(username, action, status string) {
	if username == "" {
		return
	}
	trackLock.Lock()
	defer trackLock.Unlock()
	activeTracking[username] = &PlayerActivity{
		Username:      username,
		CurrentAction: action,
		LastActive:    time.Now().Format("15:04:05 02/01/2006"),
		Status:        status,
	}
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// ==================== PAGE HANDLERS ====================

func homeHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := buildBaseData(r, "home", "Trang Chủ - PyArena CodeColosseum")
	allUsers := GlobalStore.GetLeaderboard()
	allQuestions := GlobalStore.ListQuestions("all")
	allRooms := GlobalRoomManager.ListRooms(false)
	data.Stats = map[string]int{
		"users":     len(allUsers),
		"questions": len(allQuestions),
		"rooms":     len(allRooms),
		"matches":   len(GlobalStore.GetRecentMatches(100)),
	}
	renderTemplate(w, "home.html", data)
}

func coursesHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "courses", "Lộ Trình Học Python - CodeColosseum")
	TrackPlayer(data.Username, "Đang xem lộ trình 10 bài học", "Học tập")
	renderTemplate(w, "courses.html", data)
}

func lessonHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "courses", "Học Python Thực Chiến - CodeColosseum")
	lessonID := r.URL.Query().Get("id")
	if lessonID == "" {
		lessonID = "1"
	}
	TrackPlayer(data.Username, "Đang học Bài "+lessonID, "Học & Chạy Python")
	renderTemplate(w, "lesson.html", data)
}

func arenaSelectHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "arena", "Thực Hành Bài Tập - CodeColosseum")
	TrackPlayer(data.Username, "Đang ở sảnh chọn Map thực hành", "Online")
	renderTemplate(w, "arena_select.html", data)
}

func arenaBattleHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "arena", "Thực Hành Thử Thách - CodeColosseum")
	mapID := r.URL.Query().Get("map")
	if mapID == "" {
		mapID = "1"
	}
	TrackPlayer(data.Username, "Đang thực hành Map "+mapID, "Đang giải đố")
	renderTemplate(w, "arena.html", data)
}

func speedDuelHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "speed_duel", "Đấu Trường Multiplayer - CodeColosseum")
	TrackPlayer(data.Username, "Đang ở Sảnh Đấu Trường Multiplayer", "Chờ / Thi đấu")
	renderTemplate(w, "speed_duel.html", data)
}

func leaderboardHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "leaderboard", "Bảng Xếp Hạng - CodeColosseum")
	users := GlobalStore.GetLeaderboard()
	data.Users = users
	for idx, u := range users {
		if u.Username == data.Username {
			data.UserRank = idx + 1
			break
		}
	}
	renderTemplate(w, "leaderboard.html", data)
}

func profileHandler(w http.ResponseWriter, r *http.Request) {
	data := buildBaseData(r, "profile", "Hồ Sơ Chiến Binh - CodeColosseum")
	if !data.IsLoggedIn {
		http.Redirect(w, r, "/login?next=/profile", http.StatusSeeOther)
		return
	}
	users := GlobalStore.GetLeaderboard()
	for idx, u := range users {
		if u.Username == data.Username {
			data.UserRank = idx + 1
			break
		}
	}
	data.Matches = GlobalStore.GetUserMatches(data.Username, 15)
	renderTemplate(w, "profile.html", data)
}

func adminPageHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	data := buildBaseData(r, "admin", "Bảng Điều Khiển Admin - CodeColosseum")
	renderTemplate(w, "admin.html", data)
}

// ==================== AUTH HANDLERS ====================

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if getSessionUsername(r) != "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		renderTemplate(w, "register.html", TemplateData{Title: "Đăng Ký - CodeColosseum"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirm := r.FormValue("confirm_password")

	if err := GlobalStore.RegisterUser(username, password, confirm); err != nil {
		renderTemplate(w, "register.html", TemplateData{
			Title:        "Đăng Ký - CodeColosseum",
			Error:        err.Error(),
			FormUsername: username,
		})
		return
	}

	// Auto-login right after successful registration
	token, exp := GlobalStore.CreateSession(username)
	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    token,
		Expires:  exp,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	TrackPlayer(username, "Vừa đăng ký tài khoản mới", "Online")
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if getSessionUsername(r) != "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		renderTemplate(w, "login.html", TemplateData{Title: "Đăng Nhập - CodeColosseum"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	user, err := GlobalStore.Authenticate(username, password)
	if err != nil {
		renderTemplate(w, "login.html", TemplateData{
			Title:        "Đăng Nhập - CodeColosseum",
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
	TrackPlayer(user.Username, "Vừa đăng nhập hệ thống", "Online")

	nextURL := r.URL.Query().Get("next")
	if strings.HasPrefix(nextURL, "/") && !strings.HasPrefix(nextURL, "//") {
		http.Redirect(w, r, nextURL, http.StatusSeeOther)
		return
	}
	if user.IsAdmin {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("session_token"); err == nil {
		GlobalStore.DeleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "session_token",
		Value:    "",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ==================== USER / PROGRESS / ROOM APIs ====================

func apiMeHandler(w http.ResponseWriter, r *http.Request) {
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": false})
		return
	}
	u, ok := GlobalStore.GetUser(username)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": false})
		return
	}
	u.Password = ""
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"loggedIn": true,
		"user":     u,
	})
}

func apiProgressLessonHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	var req struct {
		LessonID int `json:"lessonId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	newElo, isNew := GlobalStore.CompleteLesson(username, req.LessonID)
	TrackPlayer(username, fmt.Sprintf("Hoàn thành Bài học %d", req.LessonID), "Đạt thử thách ✓")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"saved":  true,
		"isNew":  isNew,
		"newElo": newElo,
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
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	newElo, isNew := GlobalStore.CompleteMap(username, req.MapID, req.Score)
	TrackPlayer(username, fmt.Sprintf("Hoàn thành Map %d (%d điểm)", req.MapID, req.Score), "Chiến thắng Map 🏆")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"saved":  true,
		"isNew":  isNew,
		"newElo": newElo,
	})
}

func apiProgressChallengeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	username := getSessionUsername(r)
	var req struct {
		ChallengeID string `json:"challengeId"`
		LessonID    int    `json:"lessonId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ"})
		return
	}
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"saved": false, "guest": true})
		return
	}
	newElo, isNew := GlobalStore.SolveChallenge(username, req.ChallengeID)
	if req.LessonID >= 1 && req.LessonID <= 10 {
		newElo, _ = GlobalStore.CompleteLesson(username, req.LessonID)
	}
	TrackPlayer(username, fmt.Sprintf("Giải thành công thử thách code %s", req.ChallengeID), "AC Python ✓")
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"saved":  true,
		"isNew":  isNew,
		"newElo": newElo,
	})
}

func apiHistoryHandler(w http.ResponseWriter, r *http.Request) {
	username := getSessionUsername(r)
	if username == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": false, "items": []PracticeRecord{}})
		return
	}

	switch r.Method {
	case http.MethodGet:
		items := GlobalStore.GetPracticeHistory(username)
		writeJSON(w, http.StatusOK, map[string]interface{}{"loggedIn": true, "items": items})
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

func apiRoomsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rooms := GlobalRoomManager.ListRooms(false)
		writeJSON(w, http.StatusOK, map[string]interface{}{"rooms": rooms})
	case http.MethodPost:
		var req struct {
			Name        string `json:"name"`
			Mode        string `json:"mode"`
			Topic       string `json:"topic"`
			TotalRounds int    `json:"totalRounds"`
			TimeLimit   int    `json:"timeLimit"`
			IsPrivate   bool   `json:"isPrivate"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu phòng không hợp lệ"})
			return
		}
		host := getSessionUsername(r)
		if host == "" {
			host = fmt.Sprintf("Khách_%d", time.Now().Unix()%1000)
		}
		room := GlobalRoomManager.CreateRoom(req.Name, host, req.Mode, req.Topic, req.TotalRounds, req.TimeLimit, req.IsPrivate)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"code":        room.Code,
			"name":        room.Name,
			"mode":        room.Mode,
			"topic":       room.Topic,
			"totalRounds": room.TotalRounds,
			"timeLimit":   room.TimeLimit,
			"isPrivate":   room.IsPrivate,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
	}
}

func trackActivityHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		return
	}
	var req struct {
		Action string `json:"action"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
		u := getSessionUsername(r)
		if u != "" {
			TrackPlayer(u, req.Action, req.Status)
		}
	}
	w.WriteHeader(http.StatusOK)
}

// ==================== ADMIN APIs ====================

func adminDataHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối"})
		return
	}

	trackLock.Lock()
	players := make([]*PlayerActivity, 0, len(activeTracking))
	for _, act := range activeTracking {
		players = append(players, act)
	}
	trackLock.Unlock()

	rooms := GlobalRoomManager.ListRooms(true)
	users := GlobalStore.GetLeaderboard()
	questions := GlobalStore.ListQuestions("all")
	matches := GlobalStore.GetRecentMatches(25)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"activePlayers":  players,
		"rooms":          rooms,
		"totalUsers":     len(users),
		"totalQuestions": len(questions),
		"totalMatches":   len(matches),
		"matches":        matches,
	})
}

func adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]interface{}{"users": GlobalStore.GetLeaderboard()})
	case http.MethodPost:
		var req struct {
			Action   string `json:"action"` // "reset_score", "toggle_admin", "delete"
			Username string `json:"username"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dữ liệu không hợp lệ"})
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
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Hành động không hỗ trợ"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
	}
}

func adminQuestionsHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối"})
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
		idStr := r.URL.Query().Get("id")
		id, err := strconv.Atoi(idStr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ID câu hỏi không hợp lệ"})
			return
		}
		if err := GlobalStore.DeleteQuestion(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
	}
}

func adminCloseRoomHandler(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(r); !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Truy cập bị từ chối"})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Thiếu mã phòng"})
		return
	}
	closed := GlobalRoomManager.ForceCloseRoom(req.Code)
	writeJSON(w, http.StatusOK, map[string]bool{"closed": closed})
}

func main() {
	dbPath := os.Getenv("PYARENA_DB")
	if dbPath == "" {
		dbPath = filepath.Join("data", "pyarena_db.json")
	}
	if err := InitStore(dbPath); err != nil {
		log.Fatalf("Không thể khởi tạo cơ sở dữ liệu %s: %v", dbPath, err)
	}
	StartRoomCleanupLoop()

	mux := http.NewServeMux()

	// Static assets
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// Pages
	mux.HandleFunc("/", homeHandler)
	mux.HandleFunc("/courses", coursesHandler)
	mux.HandleFunc("/lesson", lessonHandler)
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

	// WebSocket Arena
	mux.HandleFunc("/ws/arena", func(w http.ResponseWriter, r *http.Request) {
		username := getSessionUsername(r)
		if username == "" {
			guestName := strings.TrimSpace(r.URL.Query().Get("guest"))
			if guestName != "" && len([]rune(guestName)) <= 16 {
				username = "Khách_" + guestName
			} else {
				username = fmt.Sprintf("Khách#%d", time.Now().UnixNano()%900+100)
			}
		}
		ServeArenaWs(w, r, username)
	})

	// User & Gameplay APIs
	mux.HandleFunc("/api/me", apiMeHandler)
	mux.HandleFunc("/api/progress/lesson", apiProgressLessonHandler)
	mux.HandleFunc("/api/progress/map", apiProgressMapHandler)
	mux.HandleFunc("/api/progress/challenge", apiProgressChallengeHandler)
	mux.HandleFunc("/api/history", apiHistoryHandler)
	mux.HandleFunc("/api/profile/password", apiChangePasswordHandler)
	mux.HandleFunc("/api/rooms", apiRoomsHandler)
	mux.HandleFunc("/api/track-activity", trackActivityHandler)

	// Admin APIs
	mux.HandleFunc("/api/admin/active-players", adminDataHandler)
	mux.HandleFunc("/api/admin/users", adminUsersHandler)
	mux.HandleFunc("/api/admin/questions", adminQuestionsHandler)
	mux.HandleFunc("/api/admin/rooms/close", adminCloseRoomHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("🔥 PyArena CodeColosseum v2.0 đang chạy tại http://localhost:%s (DB: %s)\n", port, dbPath)
	if err := http.ListenAndServe(":"+port, securityHeadersMiddleware(mux)); err != nil {
		log.Fatal(err)
	}
}
