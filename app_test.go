package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func setupTestEnv(t *testing.T) {
	t.Helper()
	dbFile := filepath.Join(t.TempDir(), "test_pyarena.json")
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("InitStore failed: %v", err)
	}
	GlobalRoomManager = &RoomManager{rooms: make(map[string]*ArenaRoom)}
}

func TestStorePersistenceAndProgress(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "persist.json")
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("InitStore: %v", err)
	}

	// Validation checks
	if err := GlobalStore.RegisterUser("ab", "Pass@1234", "Pass@1234"); err == nil {
		t.Fatal("expected short username to fail")
	}
	if err := GlobalStore.RegisterUser("tester1", "weak", "weak"); err == nil {
		t.Fatal("expected weak password to fail")
	}
	if err := GlobalStore.RegisterUser("tester1", "Pass@1234", "Mismatch@1"); err == nil {
		t.Fatal("expected password mismatch to fail")
	}

	// Valid registration
	if err := GlobalStore.RegisterUser("tester1", "Pass@1234", "Pass@1234"); err != nil {
		t.Fatalf("RegisterUser failed: %v", err)
	}
	u, err := GlobalStore.Authenticate("tester1", "Pass@1234")
	if err != nil || u.Username != "tester1" {
		t.Fatalf("Authenticate failed: %v", err)
	}

	// Progress & Elo rewards
	newElo, isNew := GlobalStore.CompleteLesson("tester1", 1)
	if !isNew || newElo != 1015 {
		t.Fatalf("CompleteLesson unexpected: isNew=%v elo=%d", isNew, newElo)
	}
	newElo, isNew = GlobalStore.CompleteMap("tester1", 1, 200)
	if !isNew || newElo != 1040 {
		t.Fatalf("CompleteMap unexpected: isNew=%v elo=%d", isNew, newElo)
	}
	newElo, isNew = GlobalStore.SolveChallenge("tester1", "lesson_1_rect")
	if !isNew || newElo != 1060 {
		t.Fatalf("SolveChallenge unexpected: isNew=%v elo=%d", isNew, newElo)
	}

	// Question Bank CRUD
	added, err := GlobalStore.AddQuestion(QuestionItem{
		Topic:    "basic",
		Question: "Test question?",
		Options:  []string{"A", "B", "C", "D"},
		Ans:      2,
		Exp:      "Because C",
	})
	if err != nil || added.ID <= 30 {
		t.Fatalf("AddQuestion failed: %v, id=%d", err, added.ID)
	}

	// Reload store from disk to verify persistence
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("Reload InitStore failed: %v", err)
	}
	reloaded, ok := GlobalStore.GetUser("tester1")
	if !ok || reloaded.Score != 1060 || !reloaded.CompletedLessons[1] || reloaded.CompletedMaps[1] != 200 {
		t.Fatalf("Reloaded user state mismatch: %+v", reloaded)
	}
	if len(GlobalStore.ListQuestions("all")) != 31 {
		t.Fatalf("Expected 31 questions after reload, got %d", len(GlobalStore.ListQuestions("all")))
	}
}

func TestAllRoutesAndTemplatesRenderCleanly(t *testing.T) {
	setupTestEnv(t)

	// Guest pages
	guestPages := []struct {
		path   string
		substr string
	}{
		{"/", "PYARENA v2.0"},
		{"/courses", "10 Bài Học"},
		{"/lesson?id=1", "Pyodide"},
		{"/arena", "Map 1: Diệt Quái Cú Pháp"},
		{"/arena/battle?map=1", "Map 1"},
		{"/arena/battle?map=4", "codelab-wrapper"},
		{"/arena/speed-duel", "ANTI-CHEAT"},
		{"/leaderboard", "Bảng Xếp Hạng Elo"},
		{"/login", "Đăng Nhập"},
		{"/register", "Tạo Tài Khoản"},
	}

	for _, tc := range guestPages {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		w := httptest.NewRecorder()
		switch {
		case tc.path == "/":
			homeHandler(w, req)
		case tc.path == "/courses":
			coursesHandler(w, req)
		case strings.HasPrefix(tc.path, "/lesson"):
			lessonHandler(w, req)
		case tc.path == "/arena":
			arenaSelectHandler(w, req)
		case strings.HasPrefix(tc.path, "/arena/battle"):
			arenaBattleHandler(w, req)
		case tc.path == "/arena/speed-duel":
			speedDuelHandler(w, req)
		case tc.path == "/leaderboard":
			leaderboardHandler(w, req)
		case tc.path == "/login":
			loginHandler(w, req)
		case tc.path == "/register":
			registerHandler(w, req)
		}
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s returned status %d: %s", tc.path, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), tc.substr) {
			t.Fatalf("GET %s missing expected text %q", tc.path, tc.substr)
		}
	}

	// Authenticated user (/profile) & admin (/admin)
	adminTok, _ := GlobalStore.CreateSession("admin")
	adminCookie := &http.Cookie{Name: "session_token", Value: adminTok}

	reqProf := httptest.NewRequest(http.MethodGet, "/profile", nil)
	reqProf.AddCookie(adminCookie)
	wProf := httptest.NewRecorder()
	profileHandler(wProf, reqProf)
	if wProf.Code != http.StatusOK || !strings.Contains(wProf.Body.String(), "@admin") {
		t.Fatalf("GET /profile failed: %d", wProf.Code)
	}

	reqAdm := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqAdm.AddCookie(adminCookie)
	wAdm := httptest.NewRecorder()
	adminPageHandler(wAdm, reqAdm)
	if wAdm.Code != http.StatusOK || !strings.Contains(wAdm.Body.String(), "ADMIN CONSOLE") {
		t.Fatalf("GET /admin failed: %d", wAdm.Code)
	}

	// Verify /logout clears cookie
	reqOut := httptest.NewRequest(http.MethodGet, "/logout", nil)
	reqOut.AddCookie(adminCookie)
	wOut := httptest.NewRecorder()
	logoutHandler(wOut, reqOut)
	if wOut.Code != http.StatusSeeOther {
		t.Fatalf("GET /logout expected 303, got %d", wOut.Code)
	}
	if GlobalStore.GetSessionUsername(adminTok) != "" {
		t.Fatal("expected session token to be invalidated after logout")
	}
}

func TestMultiplayerAntiCheatWebSocket(t *testing.T) {
	setupTestEnv(t)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/rooms", apiRoomsHandler)
	mux.HandleFunc("/ws/arena", func(w http.ResponseWriter, r *http.Request) {
		ServeArenaWs(w, r, "chienbinh")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Create a 3-round private room via API
	body := bytes.NewBufferString(`{"name":"Test Room","mode":"1v1","topic":"all","totalRounds":3,"timeLimit":10,"isPrivate":true}`)
	resp, err := http.Post(srv.URL+"/api/rooms", "application/json", body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/rooms failed: %v", err)
	}
	var created struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created.Code == "" {
		t.Fatal("expected non-empty room code")
	}

	// Connect via WebSocket
	u, _ := url.Parse(srv.URL)
	u.Scheme = "ws"
	u.Path = "/ws/arena"
	u.RawQuery = "room=" + created.Code

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		t.Fatalf("WebSocket dial failed: %v", err)
	}
	defer conn.Close()

	// Host starts match immediately
	_ = conn.WriteJSON(map[string]interface{}{"action": "start_now"})

	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	gotQuestion := false
	gotRoundFinished := false

	for !gotRoundFinished {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("WS read failed: %v", err)
		}
		var env struct {
			Action string          `json:"action"`
			Data   json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(msg, &env)

		if env.Action == "new_round_question" {
			gotQuestion = true
			// ANTI-CHEAT ASSERTION: payload must NOT contain "ans" or "exp"
			var qPayload struct {
				Question map[string]interface{} `json:"question"`
			}
			_ = json.Unmarshal(env.Data, &qPayload)
			if _, hasAns := qPayload.Question["ans"]; hasAns {
				t.Fatal("ANTI-CHEAT FAILURE: new_round_question leaked 'ans' to client!")
			}
			if _, hasExp := qPayload.Question["exp"]; hasExp {
				t.Fatal("ANTI-CHEAT FAILURE: new_round_question leaked 'exp' to client!")
			}
			// Submit an answer
			_ = conn.WriteJSON(map[string]interface{}{"action": "submit_answer", "chosenIdx": 0})
		}
		if env.Action == "round_finished" {
			gotRoundFinished = true
			var rf map[string]interface{}
			_ = json.Unmarshal(env.Data, &rf)
			if _, ok := rf["correctIdx"]; !ok {
				t.Fatal("round_finished should reveal correctIdx")
			}
			if _, ok := rf["exp"]; !ok {
				t.Fatal("round_finished should reveal explanation")
			}
		}
	}

	if !gotQuestion || !gotRoundFinished {
		t.Fatalf("expected both question and round_finished events")
	}
}
