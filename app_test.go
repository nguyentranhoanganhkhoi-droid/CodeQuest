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

	// Friends & Room Invites test
	if err := GlobalStore.RegisterUser("friend_b", "Strong@2026", "Strong@2026"); err != nil {
		t.Fatalf("RegisterUser friend_b failed: %v", err)
	}
	if err := GlobalStore.SendFriendRequest("tester_cq", "friend_b"); err != nil {
		t.Fatalf("SendFriendRequest failed: %v", err)
	}
	if err := GlobalStore.RespondFriendRequest("friend_b", "tester_cq", true); err != nil {
		t.Fatalf("RespondFriendRequest failed: %v", err)
	}
	if err := GlobalStore.SendRoomInvite("tester_cq", "friend_b", "code", "C12345", "1v1"); err != nil {
		t.Fatalf("SendRoomInvite failed: %v", err)
	}

	// Reload from disk
	if err := InitStore(dbFile); err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	u, ok := GlobalStore.GetUser("tester_cq")
	if !ok || u.Score != 1040 || u.EXP != 250 || !u.CompletedMilestones["1.1"] {
		t.Fatalf("Reloaded user mismatch: %+v", u)
	}
	friends, _, _, invites := GlobalStore.GetFriendsOverview("friend_b")
	if len(friends) != 1 || friends[0].Username != "tester_cq" || len(invites) != 1 || invites[0].RoomCode != "C12345" {
		t.Fatalf("Reloaded friends/invites mismatch: friends=%+v invites=%+v", friends, invites)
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
		{"/code-practice", "LUYỆN CODE PYTHON"},
		{"/code-duel", "THI ĐẤU CODE SOLO 1V1"},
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
		case tc.path == "/code-practice":
			codePracticeHandler(w, req)
		case tc.path == "/code-duel":
			codeDuelHandler(w, req)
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

	reqF := httptest.NewRequest(http.MethodGet, "/friends", nil)
	reqF.AddCookie(c)
	wF := httptest.NewRecorder()
	friendsHandler(wF, reqF)
	if wF.Code != http.StatusOK || !strings.Contains(wF.Body.String(), "BẠN BÈ & LỜI MỜI CHIẾN ĐẤU") {
		t.Fatalf("GET /friends failed: %d", wF.Code)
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

func TestCodeDuel1v1RoomFlowAnd15MinTimer(t *testing.T) {
	setupCodeQuestTestEnv(t)
	GlobalCodeDuelHub = &CodeDuelHub{
		players: make(map[*CodeDuelPlayer]bool),
		rooms:   make(map[string]*CodeDuelRoom),
		queue:   []*CodeDuelPlayer{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws/code-duel", func(w http.ResponseWriter, r *http.Request) {
		ServeCodeDuelWs(GlobalCodeDuelHub, w, r, r.URL.Query().Get("gname"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dial := func(name string) *websocket.Conn {
		u, _ := url.Parse(srv.URL)
		u.Scheme = "ws"
		u.Path = "/ws/code-duel"
		u.RawQuery = "gname=" + name
		c, _, err := websocket.DefaultDialer.Dial(u.String(), nil)
		if err != nil {
			t.Fatalf("dial %s failed: %v", name, err)
		}
		return c
	}

	c1 := dial("chienbinh")
	defer c1.Close()
	_ = c1.WriteJSON(map[string]interface{}{"action": "create_room", "difficulty": "easy", "isPublic": true})
	_ = c1.SetReadDeadline(time.Now().Add(6 * time.Second))

	_, raw, err := c1.ReadMessage()
	if err != nil {
		t.Fatalf("c1 read room_state failed: %v", err)
	}
	var rs struct {
		Action string `json:"action"`
		Data   struct {
			RoomCode    string `json:"roomCode"`
			DurationSec int    `json:"durationSec"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &rs)
	if rs.Action != "room_state" || rs.Data.RoomCode == "" || rs.Data.DurationSec != 900 {
		t.Fatalf("unexpected room_state: %+v", rs)
	}

	// Second player joins by Room ID -> match auto-starts with 15 min timer!
	c2 := dial("admin")
	defer c2.Close()
	_ = c2.WriteJSON(map[string]interface{}{"action": "join_room", "roomCode": rs.Data.RoomCode})
	_ = c2.SetReadDeadline(time.Now().Add(6 * time.Second))

	gotStarted := false
	for !gotStarted {
		_, m, err := c2.ReadMessage()
		if err != nil {
			t.Fatalf("c2 read failed: %v", err)
		}
		var env struct {
			Action string          `json:"action"`
			Data   json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(m, &env)
		if env.Action == "match_started" {
			gotStarted = true
			var ms struct {
				DurationSec int                    `json:"durationSec"`
				Problem     map[string]interface{} `json:"problem"`
			}
			_ = json.Unmarshal(env.Data, &ms)
			if ms.DurationSec != 900 {
				t.Fatalf("expected 900s (15m), got %d", ms.DurationSec)
			}
			if _, leaked := ms.Problem["solution"]; leaked {
				t.Fatal("match_started must NOT leak reference solution before finish!")
			}
		}
	}

	// Player 1 solves 100% -> triggers match_finished with both codes + reference solution!
	_ = c1.WriteJSON(map[string]interface{}{"action": "submit_code", "code": "def sol(): return 1", "passedTests": 4, "totalTests": 4})
	_ = c1.SetReadDeadline(time.Now().Add(6 * time.Second))
	gotFinished := false
	for !gotFinished {
		_, m, err := c1.ReadMessage()
		if err != nil {
			t.Fatalf("c1 wait match_finished failed: %v", err)
		}
		var env struct {
			Action string `json:"action"`
			Data   struct {
				Winner   string `json:"winner"`
				Solution string `json:"solution"`
			} `json:"data"`
		}
		_ = json.Unmarshal(m, &env)
		if env.Action == "match_finished" {
			gotFinished = true
			if env.Data.Winner != "chienbinh" || env.Data.Solution == "" {
				t.Fatalf("unexpected match_finished: %+v", env.Data)
			}
		}
	}
}
