package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	mathrand "math/rand"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Player struct {
	Room     *ArenaRoom
	Conn     *websocket.Conn
	Send     chan []byte
	Username string
	Score    int
	Streak   int
	Answered bool
	Correct  int
}

type RoomInfo struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Mode        string `json:"mode"` // "1v1", "battle_royale", "solo"
	Topic       string `json:"topic"`
	TotalRounds int    `json:"totalRounds"`
	TimeLimit   int    `json:"timeLimit"`
	MaxPlayers  int    `json:"maxPlayers"`
	PlayerCount int    `json:"playerCount"`
	IsPrivate   bool   `json:"isPrivate"`
	GameRunning bool   `json:"gameRunning"`
	Host        string `json:"host"`
	Round       int    `json:"round"`
}

type ArenaRoom struct {
	Code            string
	Name            string
	Mode            string
	Topic           string
	TotalRounds     int
	TimeLimit       int
	MaxPlayers      int
	IsPrivate       bool
	Host            string
	CreatedAt       time.Time
	LastEmptyAt     time.Time

	Players         map[*Player]bool
	AllAnsweredChan chan int
	StopChan        chan struct{}
	Mutex           sync.Mutex

	GameRunning     bool
	MatchID         int
	Round           int
	RoundStartTime  time.Time
	CurrentQuestion *QuestionItem
	Closed          bool
}

type RoomManager struct {
	mu    sync.RWMutex
	rooms map[string]*ArenaRoom
}

var GlobalRoomManager = &RoomManager{
	rooms: make(map[string]*ArenaRoom),
}

func StartRoomCleanupLoop() {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			GlobalRoomManager.cleanupEmptyRooms()
		}
	}()
}

func generateRoomCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func normalizeRoomConfig(mode, topic string, rounds, timeLimit int) (string, string, int, int, int) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	maxPlayers := 2
	switch mode {
	case "battle_royale", "royale", "group":
		mode = "battle_royale"
		maxPlayers = 8
	case "solo":
		mode = "solo"
		maxPlayers = 1
	default:
		mode = "1v1"
		maxPlayers = 2
	}

	topic = strings.ToLower(strings.TrimSpace(topic))
	if topic == "" {
		topic = "all"
	}

	if rounds < 3 || rounds > 20 {
		rounds = 10
	}
	if timeLimit < 10 || timeLimit > 45 {
		timeLimit = 20
	}
	return mode, topic, rounds, timeLimit, maxPlayers
}

func (rm *RoomManager) CreateRoom(name, host, mode, topic string, rounds, timeLimit int, isPrivate bool) *ArenaRoom {
	mode, topic, rounds, timeLimit, maxPlayers := normalizeRoomConfig(mode, topic, rounds, timeLimit)

	rm.mu.Lock()
	defer rm.mu.Unlock()

	var code string
	for {
		code = generateRoomCode()
		if _, exists := rm.rooms[code]; !exists {
			break
		}
	}

	name = strings.TrimSpace(name)
	if name == "" {
		if mode == "battle_royale" {
			name = "Đấu Trường Sinh Tồn #" + code[:3]
		} else if mode == "solo" {
			name = "Luyện Tốc Độ #" + code[:3]
		} else {
			name = "Đấu Trường 1v1 #" + code[:3]
		}
	}

	room := &ArenaRoom{
		Code:            code,
		Name:            name,
		Mode:            mode,
		Topic:           topic,
		TotalRounds:     rounds,
		TimeLimit:       timeLimit,
		MaxPlayers:      maxPlayers,
		IsPrivate:       isPrivate,
		Host:            host,
		CreatedAt:       time.Now(),
		LastEmptyAt:     time.Now(),
		Players:         make(map[*Player]bool),
		AllAnsweredChan: make(chan int, 20),
		StopChan:        make(chan struct{}),
	}

	rm.rooms[code] = room
	log.Printf("[RoomManager] Tạo phòng %s (%s | %s | topic=%s | private=%v)\n", code, name, mode, topic, isPrivate)
	return room
}

func (rm *RoomManager) GetRoom(code string) (*ArenaRoom, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	r, ok := rm.rooms[code]
	return r, ok
}

func (rm *RoomManager) FindOrCreateQuickRoom(host, mode, topic string, rounds, timeLimit int) *ArenaRoom {
	mode, topic, rounds, timeLimit, _ = normalizeRoomConfig(mode, topic, rounds, timeLimit)

	if mode != "solo" {
		rm.mu.RLock()
		var candidate *ArenaRoom
		for _, r := range rm.rooms {
			r.Mutex.Lock()
			ok := !r.Closed && !r.IsPrivate && !r.GameRunning && r.Mode == mode && r.Topic == topic && len(r.Players) < r.MaxPlayers
			r.Mutex.Unlock()
			if ok {
				candidate = r
				break
			}
		}
		rm.mu.RUnlock()
		if candidate != nil {
			return candidate
		}
	}

	return rm.CreateRoom("", host, mode, topic, rounds, timeLimit, mode == "solo")
}

func (rm *RoomManager) ListRooms(includePrivate bool) []RoomInfo {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	list := make([]RoomInfo, 0, len(rm.rooms))
	for _, r := range rm.rooms {
		r.Mutex.Lock()
		if !r.Closed && (includePrivate || !r.IsPrivate) {
			list = append(list, RoomInfo{
				Code:        r.Code,
				Name:        r.Name,
				Mode:        r.Mode,
				Topic:       r.Topic,
				TotalRounds: r.TotalRounds,
				TimeLimit:   r.TimeLimit,
				MaxPlayers:  r.MaxPlayers,
				PlayerCount: len(r.Players),
				IsPrivate:   r.IsPrivate,
				GameRunning: r.GameRunning,
				Host:        r.Host,
				Round:       r.Round,
			})
		}
		r.Mutex.Unlock()
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].GameRunning != list[j].GameRunning {
			return !list[i].GameRunning
		}
		if list[i].PlayerCount != list[j].PlayerCount {
			return list[i].PlayerCount > list[j].PlayerCount
		}
		return list[i].Code < list[j].Code
	})
	return list
}

func (rm *RoomManager) ForceCloseRoom(code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	rm.mu.Lock()
	room, ok := rm.rooms[code]
	if ok {
		delete(rm.rooms, code)
	}
	rm.mu.Unlock()

	if !ok {
		return false
	}

	room.Mutex.Lock()
	room.Closed = true
	room.GameRunning = false
	room.MatchID++
	payload, _ := json.Marshal(map[string]interface{}{
		"action": "room_closed",
		"data":   map[string]string{"msg": "Phòng đấu đã được quản trị viên đóng lại."},
	})
	for p := range room.Players {
		select {
		case p.Send <- payload:
		default:
		}
		_ = p.Conn.Close()
	}
	room.Players = make(map[*Player]bool)
	room.Mutex.Unlock()
	return true
}

func (rm *RoomManager) cleanupEmptyRooms() {
	now := time.Now()
	rm.mu.Lock()
	defer rm.mu.Unlock()

	for code, r := range rm.rooms {
		r.Mutex.Lock()
		empty := len(r.Players) == 0 && !r.GameRunning && now.Sub(r.LastEmptyAt) > 45*time.Second
		if empty {
			r.Closed = true
		}
		r.Mutex.Unlock()
		if empty {
			delete(rm.rooms, code)
			log.Printf("[RoomManager] Dọn dẹp phòng trống: %s\n", code)
		}
	}
}

// ==================== ROOM GAMEPLAY & ANTI-CHEAT ====================

func (r *ArenaRoom) sendToAllLocked(action string, data interface{}) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action": action,
		"data":   data,
	})
	for p := range r.Players {
		select {
		case p.Send <- payload:
		default:
		}
	}
}

func (r *ArenaRoom) broadcastJSON(action string, data interface{}) {
	r.Mutex.Lock()
	r.sendToAllLocked(action, data)
	r.Mutex.Unlock()
}

func (p *Player) sendJSON(action string, data interface{}) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action": action,
		"data":   data,
	})
	select {
	case p.Send <- payload:
	default:
	}
}

func (r *ArenaRoom) allPlayersAnsweredLocked() bool {
	if len(r.Players) == 0 {
		return false
	}
	for p := range r.Players {
		if !p.Answered {
			return false
		}
	}
	return true
}

func (r *ArenaRoom) buildLobbyPayloadLocked() map[string]interface{} {
	type PlayerInfo struct {
		Username string `json:"username"`
		Score    int    `json:"score"`
		Streak   int    `json:"streak"`
		Correct  int    `json:"correct"`
		Answered bool   `json:"answered"`
		IsHost   bool   `json:"isHost"`
	}

	list := make([]PlayerInfo, 0, len(r.Players))
	for p := range r.Players {
		list = append(list, PlayerInfo{
			Username: p.Username,
			Score:    p.Score,
			Streak:   p.Streak,
			Correct:  p.Correct,
			Answered: p.Answered,
			IsHost:   p.Username == r.Host,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].Username < list[j].Username
	})

	return map[string]interface{}{
		"roomCode":     r.Code,
		"roomName":     r.Name,
		"mode":         r.Mode,
		"topic":        r.Topic,
		"totalRounds":  r.TotalRounds,
		"timeLimit":    r.TimeLimit,
		"maxPlayers":   r.MaxPlayers,
		"isPrivate":    r.IsPrivate,
		"host":         r.Host,
		"gameRunning":  r.GameRunning,
		"totalPlayers": len(list),
		"players":      list,
	}
}

func (r *ArenaRoom) broadcastLobbyState() {
	r.Mutex.Lock()
	data := r.buildLobbyPayloadLocked()
	r.sendToAllLocked("lobby_state", data)
	r.Mutex.Unlock()
}

func (r *ArenaRoom) addPlayer(p *Player) bool {
	r.Mutex.Lock()
	if r.Closed || len(r.Players) >= r.MaxPlayers {
		r.Mutex.Unlock()
		return false
	}
	if r.Host == "" || len(r.Players) == 0 {
		r.Host = p.Username
	}
	r.Players[p] = true
	total := len(r.Players)

	// Auto-start for public 1v1 or solo when room fills up
	shouldAutoStart := false
	if !r.GameRunning {
		if r.Mode == "solo" && total >= 1 {
			shouldAutoStart = true
		} else if !r.IsPrivate && r.Mode == "1v1" && total >= 2 {
			shouldAutoStart = true
		}
	}

	var startMatchID int
	if shouldAutoStart {
		r.GameRunning = true
		r.MatchID++
		startMatchID = r.MatchID
	}

	lobby := r.buildLobbyPayloadLocked()
	r.sendToAllLocked("lobby_state", lobby)
	r.sendToAllLocked("chat_message", map[string]interface{}{
		"sender": "HỆ THỐNG",
		"system": true,
		"text":   fmt.Sprintf("%s đã tham gia phòng %s!", p.Username, r.Code),
		"time":   time.Now().Format("15:04"),
	})
	r.Mutex.Unlock()

	if shouldAutoStart {
		go r.runMatch(startMatchID)
	}
	return true
}

func (r *ArenaRoom) removePlayer(p *Player) {
	r.Mutex.Lock()
	if _, ok := r.Players[p]; !ok {
		r.Mutex.Unlock()
		return
	}
	delete(r.Players, p)
	close(p.Send)

	total := len(r.Players)
	if total == 0 {
		r.GameRunning = false
		r.MatchID++
		r.LastEmptyAt = time.Now()
		r.Host = ""
	} else {
		if r.Host == p.Username {
			for remaining := range r.Players {
				r.Host = remaining.Username
				break
			}
		}
		if r.GameRunning && r.allPlayersAnsweredLocked() {
			select {
			case r.AllAnsweredChan <- r.Round:
			default:
			}
		}
		lobby := r.buildLobbyPayloadLocked()
		r.sendToAllLocked("lobby_state", lobby)
		r.sendToAllLocked("chat_message", map[string]interface{}{
			"sender": "HỆ THỐNG",
			"system": true,
			"text":   fmt.Sprintf("%s đã rời phòng.", p.Username),
			"time":   time.Now().Format("15:04"),
		})
	}
	r.Mutex.Unlock()
}

func (r *ArenaRoom) tryStartMatch(requester string) {
	r.Mutex.Lock()
	if r.Closed || r.GameRunning || len(r.Players) == 0 {
		r.Mutex.Unlock()
		return
	}
	if requester != "" && requester != r.Host {
		r.Mutex.Unlock()
		return
	}
	r.GameRunning = true
	r.MatchID++
	matchID := r.MatchID
	r.Mutex.Unlock()

	go r.runMatch(matchID)
}

// prepareShuffledQuestions picks random questions from GlobalStore and shuffles both order and options.
func (r *ArenaRoom) prepareShuffledQuestions() []QuestionItem {
	pool := GlobalStore.ListQuestions(r.Topic)
	if len(pool) < r.TotalRounds {
		// Fall back to full bank if topic has fewer questions than requested rounds
		pool = GlobalStore.ListQuestions("all")
	}
	if len(pool) == 0 {
		pool = defaultQuestionBank()
	}

	rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})

	count := r.TotalRounds
	if count > len(pool) {
		count = len(pool)
	}

	selected := make([]QuestionItem, 0, count)
	for i := 0; i < count; i++ {
		q := pool[i]
		// Shuffle answer options & remap Ans so option positions cannot be memorized
		perm := rng.Perm(len(q.Options))
		newOpts := make([]string, len(q.Options))
		newAns := 0
		for newIdx, oldIdx := range perm {
			newOpts[newIdx] = q.Options[oldIdx]
			if oldIdx == q.Ans {
				newAns = newIdx
			}
		}
		q.Options = newOpts
		q.Ans = newAns
		selected = append(selected, q)
	}
	return selected
}

func (r *ArenaRoom) runMatch(matchID int) {
	for i := 3; i >= 1; i-- {
		r.Mutex.Lock()
		if !r.GameRunning || r.MatchID != matchID || r.Closed {
			r.Mutex.Unlock()
			return
		}
		r.Mutex.Unlock()

		r.broadcastJSON("countdown_start", map[string]interface{}{
			"seconds":     i,
			"totalRounds": r.TotalRounds,
		})
		time.Sleep(1 * time.Second)
	}

	questions := r.prepareShuffledQuestions()
	totalQuestions := len(questions)

	r.Mutex.Lock()
	if !r.GameRunning || r.MatchID != matchID || r.Closed {
		r.Mutex.Unlock()
		return
	}
	for p := range r.Players {
		p.Score = 0
		p.Streak = 0
		p.Correct = 0
		p.Answered = false
	}
	r.Mutex.Unlock()
	r.broadcastLobbyState()

	for round := 1; round <= totalQuestions; round++ {
		r.Mutex.Lock()
		if !r.GameRunning || r.MatchID != matchID || len(r.Players) == 0 || r.Closed {
			r.GameRunning = false
			r.Mutex.Unlock()
			return
		}

		// Drain stale round signals
		for len(r.AllAnsweredChan) > 0 {
			<-r.AllAnsweredChan
		}
		for p := range r.Players {
			p.Answered = false
		}

		r.Round = round
		q := questions[round-1]
		r.CurrentQuestion = &q
		r.RoundStartTime = time.Now()
		timeLimit := r.TimeLimit

		// ANTI-CHEAT: NEVER send "ans" or "exp" in new_round_question!
		r.sendToAllLocked("new_round_question", map[string]interface{}{
			"round":       round,
			"totalRounds": totalQuestions,
			"timeLimit":   timeLimit,
			"question": map[string]interface{}{
				"id":       q.ID,
				"topic":    q.Topic,
				"question": q.Question,
				"code":     q.Code,
				"options":  q.Options,
			},
		})
		lobby := r.buildLobbyPayloadLocked()
		r.sendToAllLocked("lobby_state", lobby)
		r.Mutex.Unlock()

		timer := time.NewTimer(time.Duration(timeLimit) * time.Second)
		waiting := true
		for waiting {
			select {
			case doneRound := <-r.AllAnsweredChan:
				if doneRound == round {
					timer.Stop()
					waiting = false
				}
			case <-timer.C:
				r.Mutex.Lock()
				if r.MatchID == matchID && !r.Closed {
					for p := range r.Players {
						if !p.Answered {
							p.Answered = true
							p.Streak = 0
							p.sendJSON("answer_feedback", map[string]interface{}{
								"correct":     false,
								"scoreGained": 0,
								"totalScore":  p.Score,
								"streak":      0,
								"speedMs":     timeLimit * 1000,
								"timeout":     true,
							})
						}
					}
				}
				r.Mutex.Unlock()
				waiting = false
			}
		}

		// Reveal correct answer & explanation ONLY after everyone has answered or time ran out
		r.Mutex.Lock()
		if r.MatchID != matchID || r.Closed {
			r.Mutex.Unlock()
			return
		}
		correctText := ""
		if q.Ans >= 0 && q.Ans < len(q.Options) {
			correctText = q.Options[q.Ans]
		}
		r.sendToAllLocked("round_finished", map[string]interface{}{
			"round":       round,
			"correctIdx":  q.Ans,
			"correctText": correctText,
			"exp":         q.Exp,
		})
		lobbyAfter := r.buildLobbyPayloadLocked()
		r.sendToAllLocked("lobby_state", lobbyAfter)
		r.Mutex.Unlock()

		// Pause 2.2s so players can read the correct answer & explanation
		time.Sleep(2200 * time.Millisecond)
	}

	// Finish match & persist Elo + match history
	r.Mutex.Lock()
	if r.MatchID != matchID || r.Closed {
		r.Mutex.Unlock()
		return
	}
	r.GameRunning = false
	r.CurrentQuestion = nil

	scoresMap := make(map[string]int, len(r.Players))
	var topPlayer *Player
	maxScore := -1
	for p := range r.Players {
		scoresMap[p.Username] = p.Score
		if p.Score > maxScore {
			maxScore = p.Score
			topPlayer = p
		}
	}
	roomCode := r.Code
	mode := r.Mode
	topic := r.Topic
	r.Mutex.Unlock()

	rec := GlobalStore.RecordMultiplayerMatch(roomCode, mode, topic, totalQuestions, scoresMap)

	winMsg := fmt.Sprintf("Hoàn thành %d câu hỏi đua điểm tốc độ!", totalQuestions)
	if topPlayer != nil {
		if len(scoresMap) >= 2 {
			winMsg = fmt.Sprintf("🏆 CHIẾN THẮNG: %s dẫn đầu với %d PTS!", topPlayer.Username, topPlayer.Score)
		} else {
			winMsg = fmt.Sprintf("⚡ HOÀN THÀNH LUYỆN TẬP: %s đạt %d PTS!", topPlayer.Username, topPlayer.Score)
		}
	}

	r.broadcastLobbyState()
	r.broadcastJSON("battle_royale_game_over", map[string]interface{}{
		"msg":      winMsg,
		"isRanked": len(scoresMap) >= 2,
		"results":  rec.Players,
	})
}

// ==================== PLAYER WEBSOCKET PUMPS ====================

func (p *Player) handleIncomingMessages() {
	defer func() {
		p.Room.removePlayer(p)
		_ = p.Conn.Close()
	}()

	for {
		_, message, err := p.Conn.ReadMessage()
		if err != nil {
			break
		}

		var req struct {
			Action string `json:"action"`
			Chosen int    `json:"chosenIdx"`
			Text   string `json:"text"`
		}
		if err := json.Unmarshal(message, &req); err != nil {
			continue
		}

		switch req.Action {
		case "submit_answer":
			p.Room.Mutex.Lock()
			if p.Room.GameRunning && !p.Answered && p.Room.CurrentQuestion != nil {
				p.Answered = true
				// ANTI-CHEAT: Server measures elapsed time, ignoring any client-reported value
				elapsedMs := int(time.Since(p.Room.RoundStartTime).Milliseconds())
				maxMs := p.Room.TimeLimit * 1000
				if elapsedMs < 0 {
					elapsedMs = 0
				}
				if elapsedMs > maxMs {
					elapsedMs = maxMs
				}

				isCorrect := req.Chosen == p.Room.CurrentQuestion.Ans
				scoreGain := 0
				if isCorrect {
					p.Correct++
					p.Streak++
					speedRatio := 1.0 - (float64(elapsedMs) / float64(maxMs))
					if speedRatio < 0 {
						speedRatio = 0
					}
					speedBonus := int(speedRatio * 500.0)
					if speedBonus < 50 {
						speedBonus = 50
					}
					streakBonus := (p.Streak - 1) * 50
					if streakBonus > 200 {
						streakBonus = 200
					}
					scoreGain = 500 + speedBonus + streakBonus
					p.Score += scoreGain
				} else {
					p.Streak = 0
				}

				p.sendJSON("answer_feedback", map[string]interface{}{
					"correct":     isCorrect,
					"scoreGained": scoreGain,
					"totalScore":  p.Score,
					"streak":      p.Streak,
					"speedMs":     elapsedMs,
				})

				if p.Room.allPlayersAnsweredLocked() {
					select {
					case p.Room.AllAnsweredChan <- p.Room.Round:
					default:
					}
				}
				lobby := p.Room.buildLobbyPayloadLocked()
				p.Room.sendToAllLocked("lobby_state", lobby)
			}
			p.Room.Mutex.Unlock()

		case "start_now", "rematch":
			p.Room.tryStartMatch(p.Username)

		case "chat_message":
			txt := strings.TrimSpace(req.Text)
			if len(txt) > 0 {
				if len([]rune(txt)) > 160 {
					txt = string([]rune(txt)[:160])
				}
				p.Room.broadcastJSON("chat_message", map[string]interface{}{
					"sender": p.Username,
					"system": false,
					"text":   txt,
					"time":   time.Now().Format("15:04"),
				})
			}
		}
	}
}

func (p *Player) writePump() {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		_ = p.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-p.Send:
			if !ok {
				_ = p.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := p.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			if err := p.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func ServeArenaWs(w http.ResponseWriter, r *http.Request, username string) {
	q := r.URL.Query()
	roomCode := strings.ToUpper(strings.TrimSpace(q.Get("room")))
	mode := q.Get("mode")
	topic := q.Get("topic")

	var room *ArenaRoom
	if roomCode != "" {
		found, ok := GlobalRoomManager.GetRoom(roomCode)
		if !ok {
			http.Error(w, "Không tìm thấy phòng đấu "+roomCode, http.StatusNotFound)
			return
		}
		room = found
	} else {
		room = GlobalRoomManager.FindOrCreateQuickRoom(username, mode, topic, 10, 20)
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Lỗi WebSocket Upgrade:", err)
		return
	}

	player := &Player{
		Room:     room,
		Conn:     conn,
		Send:     make(chan []byte, 256),
		Username: username,
	}

	if !room.addPlayer(player) {
		payload, _ := json.Marshal(map[string]interface{}{
			"action": "room_error",
			"data":   map[string]string{"msg": "Phòng đấu đã đầy hoặc đã đóng."},
		})
		_ = conn.WriteMessage(websocket.TextMessage, payload)
		_ = conn.Close()
		return
	}

	TrackPlayer(username, fmt.Sprintf("Trong phòng đấu %s (%s)", room.Code, room.Mode), "Thi đấu Online")

	go player.writePump()
	go player.handleIncomingMessages()
}
