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

var ModeRequiredPlayers = map[string]int{
	"solo": 1,
	"1v1":  2,
	"2v2":  4,
	"3v3":  6,
	"5v5":  10,
}

type MatchRoom struct {
	ID              string
	Mode            string
	IsPrivate       bool
	Host            string
	Players         map[*Player]bool
	AllAnsweredChan chan int
	CurrentQuestion *QuestionItem
	Round           int
	TotalRounds     int
	TimeLimit       int
	RoundStartTime  time.Time
	Active          bool
	Running         bool
}

type Player struct {
	Hub          *ArenaHub
	Conn         *websocket.Conn
	Send         chan []byte
	ClientID     string
	Username     string
	Score        int
	Streak       int
	SelectedMode string
	InQueue      bool
	Team         string // "BLUE" or "RED"
	Answered     bool
	Room         *MatchRoom
}

type LiveRoomSummary struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	PlayerCount int    `json:"playerCount"`
	MaxPlayers  int    `json:"maxPlayers"`
	Running     bool   `json:"running"`
	IsPrivate   bool   `json:"isPrivate"`
	Round       int    `json:"round"`
	Host        string `json:"host"`
}

type ArenaHub struct {
	Players     map[*Player]bool
	Rooms       map[string]*MatchRoom
	Register    chan *Player
	Unregister  chan *Player
	Mutex       sync.Mutex
	NextRoomSeq int
}

var GlobalArenaHub = &ArenaHub{
	Players:    make(map[*Player]bool),
	Rooms:      make(map[string]*MatchRoom),
	Register:   make(chan *Player),
	Unregister: make(chan *Player),
}

func generateInviteCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	// First digit 1..9 so it's always a clean 6-digit numeric room ID (e.g. 482916)
	b[0] = '1' + (b[0] % 9)
	for i := 1; i < 6; i++ {
		b[i] = '0' + (b[i] % 10)
	}
	return string(b)
}

func (h *ArenaHub) removePlayerLocked(p *Player) *MatchRoom {
	room := p.Room
	if _, ok := h.Players[p]; ok {
		delete(h.Players, p)
		close(p.Send)
	}
	if room != nil {
		delete(room.Players, p)
		p.Room = nil
		if len(room.Players) == 0 {
			room.Active = false
			room.Running = false
			delete(h.Rooms, room.ID)
		} else {
			if room.Host == p.Username {
				for rem := range room.Players {
					room.Host = rem.Username
					break
				}
			}
			if room.Running && h.checkRoomAllAnsweredLocked(room) {
				select {
				case room.AllAnsweredChan <- room.Round:
				default:
				}
			}
		}
	}
	return room
}

func (h *ArenaHub) Run() {
	for {
		select {
		case p := <-h.Register:
			var affectedRooms []*MatchRoom
			h.Mutex.Lock()
			// Deduplicate same browser tab ClientID
			if p.ClientID != "" {
				for existing := range h.Players {
					if existing.ClientID == p.ClientID && existing != p {
						r := h.removePlayerLocked(existing)
						if r != nil && r.Active {
							affectedRooms = append(affectedRooms, r)
						}
					}
				}
			}
			h.Players[p] = true
			h.Mutex.Unlock()

			for _, r := range affectedRooms {
				h.broadcastRoomState(r)
			}
			h.broadcastLobbyQueues()

		case p := <-h.Unregister:
			h.Mutex.Lock()
			room := h.removePlayerLocked(p)
			h.Mutex.Unlock()

			if room != nil && room.Active {
				h.broadcastRoomState(room)
			}
			h.broadcastLobbyQueues()
		}
	}
}

func (h *ArenaHub) ListActiveRooms() []LiveRoomSummary {
	h.Mutex.Lock()
	defer h.Mutex.Unlock()

	list := make([]LiveRoomSummary, 0, len(h.Rooms))
	for _, r := range h.Rooms {
		if !r.Active {
			continue
		}
		maxP := ModeRequiredPlayers[r.Mode]
		if maxP == 0 {
			maxP = 2
		}
		list = append(list, LiveRoomSummary{
			ID:          r.ID,
			Mode:        r.Mode,
			PlayerCount: len(r.Players),
			MaxPlayers:  maxP,
			Running:     r.Running,
			IsPrivate:   r.IsPrivate,
			Round:       r.Round,
			Host:        r.Host,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

func (h *ArenaHub) ForceCloseRoom(roomID string) bool {
	h.Mutex.Lock()
	room, ok := h.Rooms[roomID]
	if !ok {
		h.Mutex.Unlock()
		return false
	}
	room.Active = false
	room.Running = false
	payload, _ := json.Marshal(map[string]interface{}{
		"action": "room_closed",
		"data":   map[string]string{"msg": "Phòng đấu đã được Admin đóng."},
	})
	for p := range room.Players {
		select {
		case p.Send <- payload:
		default:
		}
		p.Room = nil
		p.InQueue = false
	}
	delete(h.Rooms, roomID)
	h.Mutex.Unlock()
	h.broadcastLobbyQueues()
	return true
}

func (h *ArenaHub) checkRoomAllAnsweredLocked(room *MatchRoom) bool {
	if len(room.Players) == 0 {
		return false
	}
	for p := range room.Players {
		if !p.Answered {
			return false
		}
	}
	return true
}

func (h *ArenaHub) tryMatchmakingLocked(mode string) {
	required, ok := ModeRequiredPlayers[mode]
	if !ok {
		required = 2
	}

	var waiting []*Player
	for p := range h.Players {
		if p.Room == nil && p.InQueue && p.SelectedMode == mode {
			waiting = append(waiting, p)
		}
	}

	rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	for len(waiting) >= required {
		rng.Shuffle(len(waiting), func(i, j int) {
			waiting[i], waiting[j] = waiting[j], waiting[i]
		})

		matchedGroup := waiting[:required]
		waiting = waiting[required:]

		h.NextRoomSeq++
		roomID := fmt.Sprintf("M%03d", h.NextRoomSeq)
		room := &MatchRoom{
			ID:              roomID,
			Mode:            mode,
			Players:         make(map[*Player]bool),
			AllAnsweredChan: make(chan int, 20),
			TotalRounds:     10,
			TimeLimit:       20,
			Active:          true,
			Running:         true,
			Host:            matchedGroup[0].Username,
		}
		h.Rooms[room.ID] = room

		half := required / 2
		if half == 0 {
			half = 1
		}
		for idx, pl := range matchedGroup {
			pl.InQueue = false
			pl.Room = room
			pl.Score = 0
			pl.Streak = 0
			pl.Answered = false
			if idx < half {
				pl.Team = "BLUE"
			} else {
				pl.Team = "RED"
			}
			room.Players[pl] = true
		}

		log.Printf("⚡ [Phòng #%s] Chế độ %s (%d chiến binh) bắt đầu!\n", room.ID, strings.ToUpper(mode), required)
		go h.runRoomMatch(room)
	}
}

func (h *ArenaHub) broadcastLobbyQueues() {
	h.Mutex.Lock()
	defer h.Mutex.Unlock()

	queueCounts := map[string]int{
		"1v1": 0,
		"2v2": 0,
		"3v3": 0,
		"5v5": 0,
	}

	for p := range h.Players {
		if p.Room == nil && p.InQueue {
			queueCounts[p.SelectedMode]++
		}
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"action": "lobby_queues",
		"data": map[string]interface{}{
			"queues": queueCounts,
		},
	})

	for p := range h.Players {
		if p.Room == nil {
			select {
			case p.Send <- payload:
			default:
			}
		}
	}
}

func (h *ArenaHub) broadcastRoomState(room *MatchRoom) {
	h.Mutex.Lock()
	defer h.Mutex.Unlock()

	type RoomPlayerInfo struct {
		Username string `json:"username"`
		Team     string `json:"team"`
		Score    int    `json:"score"`
		Streak   int    `json:"streak"`
		Answered bool   `json:"answered"`
		IsHost   bool   `json:"isHost"`
	}

	list := make([]RoomPlayerInfo, 0, len(room.Players))
	blueScore := 0
	redScore := 0

	for p := range room.Players {
		if p.Team == "BLUE" {
			blueScore += p.Score
		} else {
			redScore += p.Score
		}
		list = append(list, RoomPlayerInfo{
			Username: p.Username,
			Team:     p.Team,
			Score:    p.Score,
			Streak:   p.Streak,
			Answered: p.Answered,
			IsHost:   p.Username == room.Host,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].Username < list[j].Username
	})

	payload, _ := json.Marshal(map[string]interface{}{
		"action": "room_state",
		"data": map[string]interface{}{
			"roomId":    room.ID,
			"mode":      room.Mode,
			"isPrivate": room.IsPrivate,
			"host":      room.Host,
			"running":   room.Running,
			"blueScore": blueScore,
			"redScore":  redScore,
			"players":   list,
		},
	})

	for p := range room.Players {
		select {
		case p.Send <- payload:
		default:
		}
	}
}

func (h *ArenaHub) broadcastToRoom(room *MatchRoom, action string, data interface{}) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action": action,
		"data":   data,
	})
	h.Mutex.Lock()
	defer h.Mutex.Unlock()
	for p := range room.Players {
		select {
		case p.Send <- payload:
		default:
		}
	}
}

func (h *ArenaHub) cleanupEmptyRoom(room *MatchRoom) {
	h.Mutex.Lock()
	room.Active = false
	room.Running = false
	delete(h.Rooms, room.ID)
	h.Mutex.Unlock()
	h.broadcastLobbyQueues()
}

// prepareShuffledQuestions picks random questions from persistent Question Bank and shuffles answer options!
func prepareShuffledQuestions(total int) []QuestionItem {
	pool := GlobalStore.ListQuestions("all")
	if len(pool) == 0 {
		pool = defaultQuestionBank()
	}
	rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})

	if total > len(pool) {
		total = len(pool)
	}
	selected := make([]QuestionItem, 0, total)
	for i := 0; i < total; i++ {
		q := pool[i]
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

func (h *ArenaHub) runRoomMatch(room *MatchRoom) {
	h.broadcastRoomState(room)
	h.broadcastLobbyQueues()

	for i := 3; i >= 1; i-- {
		h.Mutex.Lock()
		if !room.Active || len(room.Players) == 0 {
			h.Mutex.Unlock()
			h.cleanupEmptyRoom(room)
			return
		}
		h.Mutex.Unlock()

		h.broadcastToRoom(room, "match_found_countdown", map[string]interface{}{
			"seconds": i,
			"roomId":  room.ID,
			"mode":    strings.ToUpper(room.Mode),
		})
		time.Sleep(1 * time.Second)
	}

	questions := prepareShuffledQuestions(room.TotalRounds)
	totalQuestions := len(questions)

	for round := 1; round <= totalQuestions; round++ {
		h.Mutex.Lock()
		if !room.Active || len(room.Players) == 0 {
			h.Mutex.Unlock()
			h.cleanupEmptyRoom(room)
			return
		}

		for len(room.AllAnsweredChan) > 0 {
			<-room.AllAnsweredChan
		}
		for p := range room.Players {
			p.Answered = false
		}

		room.Round = round
		q := questions[round-1]
		room.CurrentQuestion = &q
		room.RoundStartTime = time.Now()
		timeLimit := room.TimeLimit
		h.Mutex.Unlock()

		h.broadcastRoomState(room)
		// ANTI-CHEAT: NEVER send "ans" or "exp" before the round finishes!
		h.broadcastToRoom(room, "new_round_question", map[string]interface{}{
			"roomId":      room.ID,
			"mode":        strings.ToUpper(room.Mode),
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

		timer := time.NewTimer(time.Duration(timeLimit) * time.Second)
		waiting := true
		for waiting {
			select {
			case doneRound := <-room.AllAnsweredChan:
				if doneRound == round {
					timer.Stop()
					waiting = false
				}
			case <-timer.C:
				h.Mutex.Lock()
				if room.Active {
					for p := range room.Players {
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
				h.Mutex.Unlock()
				waiting = false
			}
		}

		correctText := ""
		if q.Ans >= 0 && q.Ans < len(q.Options) {
			correctText = q.Options[q.Ans]
		}
		h.broadcastRoomState(room)
		// Reveal correct answer & explanation ONLY after everyone has answered / time expired
		h.broadcastToRoom(room, "round_finished", map[string]interface{}{
			"round":       round,
			"correctIdx":  q.Ans,
			"correctText": correctText,
			"exp":         q.Exp,
		})

		time.Sleep(2000 * time.Millisecond)
	}

	h.Mutex.Lock()
	if !room.Active {
		delete(h.Rooms, room.ID)
		h.Mutex.Unlock()
		return
	}
	room.Active = false
	room.Running = false

	blueTotal := 0
	redTotal := 0
	var participants []TeamMatchParticipant
	for p := range room.Players {
		if p.Team == "BLUE" {
			blueTotal += p.Score
		} else {
			redTotal += p.Score
		}
		participants = append(participants, TeamMatchParticipant{
			Username: p.Username,
			Team:     p.Team,
			Score:    p.Score,
		})
	}
	roomID := room.ID
	mode := room.Mode
	playersSnap := make([]*Player, 0, len(room.Players))
	for p := range room.Players {
		playersSnap = append(playersSnap, p)
	}
	delete(h.Rooms, room.ID)
	h.Mutex.Unlock()

	rec := GlobalStore.RecordTeamMatch(roomID, mode, blueTotal, redTotal, participants)

	var resultTitle string
	if mode == "solo" {
		resultTitle = fmt.Sprintf("⚡ HOÀN THÀNH LUYỆN TỐC ĐỘ SOLO! (%d PTS)", blueTotal)
	} else if blueTotal > redTotal {
		resultTitle = fmt.Sprintf("🔵 ĐỘI XANH CHIẾN THẮNG! (%d - %d PTS)", blueTotal, redTotal)
	} else if redTotal > blueTotal {
		resultTitle = fmt.Sprintf("🔴 ĐỘI ĐỎ CHIẾN THẮNG! (%d - %d PTS)", blueTotal, redTotal)
	} else {
		resultTitle = fmt.Sprintf("⚖️ HAI ĐỘI HÒA NHAU! (%d - %d PTS)", blueTotal, redTotal)
	}
	if rec.MVP != "" && mode != "solo" {
		resultTitle += fmt.Sprintf(" | 🌟 MVP: %s", rec.MVP)
	}

	endPayload, _ := json.Marshal(map[string]interface{}{
		"action": "battle_royale_game_over",
		"data": map[string]interface{}{
			"msg":       resultTitle,
			"blueScore": blueTotal,
			"redScore":  redTotal,
			"results":   rec.Players,
		},
	})

	h.Mutex.Lock()
	for _, p := range playersSnap {
		select {
		case p.Send <- endPayload:
		default:
		}
		p.Room = nil
		p.InQueue = false
		p.Answered = false
	}
	h.Mutex.Unlock()

	h.broadcastLobbyQueues()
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

func (p *Player) handleIncomingMessages() {
	defer func() {
		p.Hub.Unregister <- p
		_ = p.Conn.Close()
	}()

	for {
		_, message, err := p.Conn.ReadMessage()
		if err != nil {
			break
		}

		var req struct {
			Action     string `json:"action"`
			Mode       string `json:"mode"`
			Ready      bool   `json:"ready"`
			CustomName string `json:"customName"`
			RoomCode   string `json:"roomCode"`
			Chosen     int    `json:"chosenIdx"`
			Text       string `json:"text"`
		}
		if err := json.Unmarshal(message, &req); err != nil {
			continue
		}

		switch req.Action {
		case "join_queue":
			p.Hub.Mutex.Lock()
			if p.Room == nil {
				cleanName := strings.TrimSpace(req.CustomName)
				if cleanName != "" && len([]rune(cleanName)) <= 24 {
					p.Username = cleanName
				}
				mode := strings.ToLower(strings.TrimSpace(req.Mode))
				if _, ok := ModeRequiredPlayers[mode]; !ok {
					mode = "1v1"
				}
				p.SelectedMode = mode
				p.InQueue = req.Ready
				if p.InQueue {
					p.Hub.tryMatchmakingLocked(mode)
				}
			}
			p.Hub.Mutex.Unlock()
			p.Hub.broadcastLobbyQueues()

		case "create_private":
			p.Hub.Mutex.Lock()
			if p.Room == nil {
				cleanName := strings.TrimSpace(req.CustomName)
				if cleanName != "" && len([]rune(cleanName)) <= 24 {
					p.Username = cleanName
				}
				mode := strings.ToLower(strings.TrimSpace(req.Mode))
				if _, ok := ModeRequiredPlayers[mode]; !ok || mode == "solo" {
					mode = "1v1"
				}
				code := generateInviteCode()
				for p.Hub.Rooms[code] != nil {
					code = generateInviteCode()
				}
				room := &MatchRoom{
					ID:              code,
					Mode:            mode,
					IsPrivate:       true,
					Host:            p.Username,
					Players:         make(map[*Player]bool),
					AllAnsweredChan: make(chan int, 20),
					TotalRounds:     10,
					TimeLimit:       20,
					Active:          true,
					Running:         false,
				}
				p.InQueue = false
				p.Room = room
				p.Team = "BLUE"
				p.Score = 0
				p.Streak = 0
				p.Answered = false
				room.Players[p] = true
				p.Hub.Rooms[code] = room
				p.Hub.Mutex.Unlock()
				p.Hub.broadcastRoomState(room)
				p.Hub.broadcastLobbyQueues()
				continue
			}
			p.Hub.Mutex.Unlock()

		case "join_private":
			code := strings.ToUpper(strings.TrimSpace(req.RoomCode))
			p.Hub.Mutex.Lock()
			room, ok := p.Hub.Rooms[code]
			if !ok || !room.Active || room.Running {
				p.Hub.Mutex.Unlock()
				p.sendJSON("room_error", map[string]string{"msg": "Không tìm thấy phòng " + code + " hoặc trận đấu đã bắt đầu."})
				continue
			}
			maxP := ModeRequiredPlayers[room.Mode]
			if maxP < 2 {
				maxP = 10
			}
			if len(room.Players) >= maxP {
				p.Hub.Mutex.Unlock()
				p.sendJSON("room_error", map[string]string{"msg": "Phòng " + code + " đã đầy người chơi."})
				continue
			}
			if p.Room == nil {
				cleanName := strings.TrimSpace(req.CustomName)
				if cleanName != "" && len([]rune(cleanName)) <= 24 {
					p.Username = cleanName
				}
				blueCount, redCount := 0, 0
				for pl := range room.Players {
					if pl.Team == "BLUE" {
						blueCount++
					} else {
						redCount++
					}
				}
				if blueCount <= redCount {
					p.Team = "BLUE"
				} else {
					p.Team = "RED"
				}
				p.InQueue = false
				p.Room = room
				p.Score = 0
				p.Streak = 0
				p.Answered = false
				room.Players[p] = true
			}
			p.Hub.Mutex.Unlock()
			p.Hub.broadcastRoomState(room)
			p.Hub.broadcastLobbyQueues()

		case "start_private":
			p.Hub.Mutex.Lock()
			room := p.Room
			if room != nil && room.Active && !room.Running && room.Host == p.Username {
				room.Running = true
				p.Hub.Mutex.Unlock()
				go p.Hub.runRoomMatch(room)
				continue
			}
			p.Hub.Mutex.Unlock()

		case "leave_private":
			p.Hub.Mutex.Lock()
			room := p.Room
			if room != nil && !room.Running {
				delete(room.Players, p)
				p.Room = nil
				if len(room.Players) == 0 {
					room.Active = false
					delete(p.Hub.Rooms, room.ID)
				} else if room.Host == p.Username {
					for rem := range room.Players {
						room.Host = rem.Username
						break
					}
				}
				p.Hub.Mutex.Unlock()
				if room.Active {
					p.Hub.broadcastRoomState(room)
				}
				p.Hub.broadcastLobbyQueues()
				continue
			}
			p.Hub.Mutex.Unlock()

		case "submit_answer":
			p.Hub.Mutex.Lock()
			room := p.Room
			if room != nil && room.Active && room.Running && !p.Answered && room.CurrentQuestion != nil {
				p.Answered = true
				// ANTI-CHEAT: Server measures elapsed time, ignoring any client-supplied value
				elapsedMs := int(time.Since(room.RoundStartTime).Milliseconds())
				maxMs := room.TimeLimit * 1000
				if elapsedMs < 0 {
					elapsedMs = 0
				}
				if elapsedMs > maxMs {
					elapsedMs = maxMs
				}

				isCorrect := req.Chosen == room.CurrentQuestion.Ans
				scoreGain := 0
				if isCorrect {
					p.Streak++
					ratio := 1.0 - (float64(elapsedMs) / float64(maxMs))
					if ratio < 0 {
						ratio = 0
					}
					speedBonus := int(ratio * 500.0)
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

				if p.Hub.checkRoomAllAnsweredLocked(room) {
					select {
					case room.AllAnsweredChan <- room.Round:
					default:
					}
				}
			}
			p.Hub.Mutex.Unlock()

			if room != nil {
				p.Hub.broadcastRoomState(room)
			}

		case "chat_message":
			txt := strings.TrimSpace(req.Text)
			if len(txt) > 0 && p.Room != nil {
				if len([]rune(txt)) > 140 {
					txt = string([]rune(txt)[:140])
				}
				p.Hub.broadcastToRoom(p.Room, "chat_message", map[string]interface{}{
					"sender": p.Username,
					"team":   p.Team,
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

func ServeArenaWs(hub *ArenaHub, w http.ResponseWriter, r *http.Request, username string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Lỗi WebSocket Upgrade:", err)
		return
	}

	clientID := strings.TrimSpace(r.URL.Query().Get("cid"))
	customGuest := strings.TrimSpace(r.URL.Query().Get("gname"))
	if strings.HasPrefix(username, "Khách #") && customGuest != "" {
		username = customGuest
	}

	player := &Player{
		Hub:          hub,
		Conn:         conn,
		Send:         make(chan []byte, 256),
		ClientID:     clientID,
		Username:     username,
		SelectedMode: "1v1",
	}

	hub.Register <- player

	go player.writePump()
	go player.handleIncomingMessages()
}
