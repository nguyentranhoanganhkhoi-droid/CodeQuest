package main

import (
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

func setupCodeQuestTestEnv(t *testing.T) {
	t.Helper()
	dbFile := filepath.Join(t.TempDir(), "test_codequest.json")
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("InitStore failed: %v", err)
	}
	GlobalArenaHub = &ArenaHub{
		Players:    make(map[*Player]bool),
		Rooms:      make(map[string]*MatchRoom),
		Register:   make(chan *Player),
		Unregister: make(chan *Player),
	}
	go GlobalArenaHub.Run()
}

func TestCodeQuestStorePersistence(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "persist_cq4.json")
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("InitStore: %v", err)
	}

	if err := GlobalStore.RegisterUser("tester_cq", "Strong@2026", "Strong@2026"); err != nil {
		t.Fatalf("RegisterUser failed: %v", err)
	}
	exp, elo, isNew := GlobalStore.CompleteMilestone("tester_cq", "1.1")
	if !isNew || exp != 100 || elo != 1015 {
		t.Fatalf("CompleteMilestone unexpected: isNew=%v exp=%d elo=%d", isNew, exp, elo)
	}
	elo, isNew = GlobalStore.CompleteMap("tester_cq", 1, 200)
	if !isNew || elo != 1040 {
		t.Fatalf("CompleteMap unexpected: isNew=%v elo=%d", isNew, elo)
	}

	// Reload from disk
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	u, ok := GlobalStore.GetUser("tester_cq")
	if !ok || u.Score != 1040 || u.EXP != 250 || !u.CompletedMilestones["1.1"] {
		t.Fatalf("Reloaded user mismatch: %+v", u)
	}
}

func TestCodeQuest4AllTemplatesRender(t *testing.T) {
	setupCodeQuestTestEnv(t)

	pages := []struct {
		path   string
		substr string
	}{
		{"/", "CODEQUEST // PYTHON TRAINING"},
		{"/courses", "CODEQUEST // HỆ THỐNG ĐÀO TẠO"},
		{"/lesson?id=1", "PYODIDE"},
		{"/arena", "Thực Hành Bài Tập: 3 Bản Đồ Thử Thách"},
		{"/arena/battle?map=1", "Map 1"},
		{"/arena/speed-duel", "ĐẤU TRƯỜNG KIẾN THỨC PYTHON"},
		{"/leaderboard", "BẢNG VINH DANH CHIẾN BINH CODEQUEST"},
		{"/login", "ĐĂNG NHẬP HỆ THỐNG"},
		{"/register", "KHỞI TẠO CHIẾN BINH"},
	}

	for _, tc := range pages {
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
			t.Fatalf("GET %s failed with %d: %s", tc.path, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), tc.substr) {
			t.Fatalf("GET %s missing expected text %q", tc.path, tc.substr)
		}
	}

	// Authenticated profile & admin
	tok, _ := GlobalStore.CreateSession("admin")
	c := &http.Cookie{Name: "session_token", Value: tok}

	reqP := httptest.NewRequest(http.MethodGet, "/profile", nil)
	reqP.AddCookie(c)
	wP := httptest.NewRecorder()
	profileHandler(wP, reqP)
	if wP.Code != http.StatusOK || !strings.Contains(wP.Body.String(), "@admin") {
		t.Fatalf("GET /profile failed: %d", wP.Code)
	}

	reqA := httptest.NewRequest(http.MethodGet, "/admin", nil)
	reqA.AddCookie(c)
	wA := httptest.NewRecorder()
	adminPageHandler(wA, reqA)
	if wA.Code != http.StatusOK || !strings.Contains(wA.Body.String(), "ADMIN COMMAND CONSOLE 4.0") {
		t.Fatalf("GET /admin failed: %d", wA.Code)
	}
}

func TestCodeQuest4AntiCheatSoloAndPrivateRoom(t *testing.T) {
	setupCodeQuestTestEnv(t)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws/arena", func(w http.ResponseWriter, r *http.Request) {
		ServeArenaWs(GlobalArenaHub, w, r, "chienbinh")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	u.Scheme = "ws"
	u.Path = "/ws/arena"
	u.RawQuery = "cid=tab1&gname=chienbinh"

	conn, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	// Create private room and start immediately as host
	_ = conn.WriteJSON(map[string]interface{}{"action": "create_private", "mode": "1v1", "customName": "chienbinh"})
	_ = conn.SetReadDeadline(time.Now().Add(9 * time.Second))

	started := false
	gotQuestion := false
	gotFinished := false

	for !gotFinished {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("WS read failed: %v", err)
		}
		var env struct {
			Action string          `json:"action"`
			Data   json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(msg, &env)

		if env.Action == "room_state" && !started {
			started = true
			_ = conn.WriteJSON(map[string]interface{}{"action": "start_private"})
		}
		if env.Action == "new_round_question" {
			gotQuestion = true
			var qPayload struct {
				Question map[string]interface{} `json:"question"`
			}
			_ = json.Unmarshal(env.Data, &qPayload)
			if _, hasAns := qPayload.Question["ans"]; hasAns {
				t.Fatal("ANTI-CHEAT FAILURE: new_round_question leaked 'ans'!")
			}
			if _, hasExp := qPayload.Question["exp"]; hasExp {
				t.Fatal("ANTI-CHEAT FAILURE: new_round_question leaked 'exp'!")
			}
			_ = conn.WriteJSON(map[string]interface{}{"action": "submit_answer", "chosenIdx": 0})
		}
		if env.Action == "round_finished" {
			gotFinished = true
			var rf map[string]interface{}
			_ = json.Unmarshal(env.Data, &rf)
			if _, ok := rf["correctIdx"]; !ok {
				t.Fatal("round_finished missing correctIdx")
			}
			if _, ok := rf["exp"]; !ok {
				t.Fatal("round_finished missing exp")
			}
		}
	}

	if !gotQuestion || !gotFinished {
		t.Fatal("expected question and round_finished events")
	}
}
