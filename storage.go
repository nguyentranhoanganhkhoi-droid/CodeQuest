package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type RoomInvite struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	RoomType  string `json:"roomType"` // "quiz" or "code"
	RoomCode  string `json:"roomCode"`
	Mode      string `json:"mode"`
	CreatedAt string `json:"createdAt"`
}

type User struct {
	Username            string          `json:"username"`
	Password            string          `json:"password"`
	IsAdmin             bool            `json:"isAdmin"`
	Score               int             `json:"score"` // Arena Elo rating (default 1000)
	CodeScore           int             `json:"codeScore"` // Code Duel Elo rating (default 1000)
	EXP                 int             `json:"exp"`   // Milestone EXP (0..900+)
	Wins                int             `json:"wins"`
	Losses              int             `json:"losses"`
	MatchesPlayed       int             `json:"matchesPlayed"`
	CodeWins            int             `json:"codeWins"`
	CodeLosses          int             `json:"codeLosses"`
	CodeMatches         int             `json:"codeMatches"`
	TotalPoints         int             `json:"totalPoints"`
	CompletedMilestones map[string]bool `json:"completedMilestones"` // e.g. "1.1", "2.3"
	CompletedMaps       map[int]int     `json:"completedMaps"`       // mapID -> best score
	SolvedChallenges    map[string]bool `json:"solvedChallenges"`
	Friends             []string        `json:"friends"`
	FriendRequestsIn    []string        `json:"friendRequestsIn"`
	FriendRequestsOut   []string        `json:"friendRequestsOut"`
	RoomInvites         []RoomInvite    `json:"roomInvites"`
	CreatedAt           string          `json:"createdAt"`
	LastLoginAt         string          `json:"lastLoginAt"`
}

type Session struct {
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type ActivityLog struct {
	Time   string `json:"time"`
	Action string `json:"action"`
	Status string `json:"status"`
}

type PlayerActivity struct {
	Username      string        `json:"username"`
	IsOnline      bool          `json:"isOnline"`
	CurrentAction string        `json:"currentAction"`
	LastActive    string        `json:"lastActive"`
	LastExitTime  string        `json:"lastExitTime"`
	Status        string        `json:"status"`
	TotalScore    int           `json:"totalScore"`
	History       []ActivityLog `json:"history"`
}

type QuestionItem struct {
	ID       int      `json:"id"`
	Topic    string   `json:"topic"` // "basic", "control", "data", "functions", "oop", "advanced"
	Question string   `json:"question"`
	Code     string   `json:"code"`
	Options  []string `json:"options"`
	Ans      int      `json:"ans"`
	Exp      string   `json:"exp"`
}

type MatchPlayerResult struct {
	Username string `json:"username"`
	Team     string `json:"team"`
	Score    int    `json:"score"`
	EloDelta int    `json:"eloDelta"`
	NewElo   int    `json:"newElo"`
}

type MatchRecord struct {
	ID         int                 `json:"id"`
	RoomID     string              `json:"roomId"`
	Mode       string              `json:"mode"`
	BlueScore  int                 `json:"blueScore"`
	RedScore   int                 `json:"redScore"`
	WinnerTeam string              `json:"winnerTeam"`
	MVP        string              `json:"mvp"`
	Players    []MatchPlayerResult `json:"players"`
	PlayedAt   string              `json:"playedAt"`
}

type PracticeRecord struct {
	Key           string `json:"key"`
	MapName       string `json:"mapName"`
	Question      string `json:"question"`
	Code          string `json:"code"`
	UserChoice    string `json:"userChoice"`
	CorrectChoice string `json:"correctChoice"`
	IsCorrect     bool   `json:"isCorrect"`
	Explanation   string `json:"explanation"`
	Timestamp     string `json:"timestamp"`
	TimestampRaw  int64  `json:"timestampRaw"`
}

type CodeDuelPlayerRecord struct {
	Username     string `json:"username"`
	PassedTests  int    `json:"passedTests"`
	TotalTests   int    `json:"totalTests"`
	ElapsedSec   int    `json:"elapsedSec"`
	Solved       bool   `json:"solved"`
	Code         string `json:"code"`
	EloDelta     int    `json:"eloDelta"`
	NewElo       int    `json:"newElo"`
}

type CodeDuelRecord struct {
	ID           int                    `json:"id"`
	RoomCode     string                 `json:"roomCode"`
	ProblemID    string                 `json:"problemId"`
	ProblemTitle string                 `json:"problemTitle"`
	Winner       string                 `json:"winner"`
	Players      []CodeDuelPlayerRecord `json:"players"`
	PlayedAt     string                 `json:"playedAt"`
}

type DBData struct {
	Users           map[string]*User                     `json:"users"`
	Sessions        map[string]*Session                  `json:"sessions"`
	Activities      map[string]*PlayerActivity           `json:"activities"`
	Questions       []QuestionItem                       `json:"questions"`
	NextQuestionID  int                                  `json:"nextQuestionId"`
	Matches         []MatchRecord                        `json:"matches"`
	NextMatchID     int                                  `json:"nextMatchId"`
	CodeDuels       []CodeDuelRecord                     `json:"codeDuels"`
	NextCodeDuelID  int                                  `json:"nextCodeDuelId"`
	PracticeHistory map[string]map[string]PracticeRecord `json:"practiceHistory"`
}

type Store struct {
	mu       sync.RWMutex
	filePath string
	data     DBData
}

var (
	GlobalStore   *Store
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_]{3,24}$`)
)

func InitStore(filePath string) error {
	s := &Store{
		filePath: filePath,
		data: DBData{
			Users:           make(map[string]*User),
			Sessions:        make(map[string]*Session),
			Activities:      make(map[string]*PlayerActivity),
			Questions:       []QuestionItem{},
			NextQuestionID:  1,
			Matches:         []MatchRecord{},
			NextMatchID:     1,
			CodeDuels:       []CodeDuelRecord{},
			NextCodeDuelID:  1,
			PracticeHistory: make(map[string]map[string]PracticeRecord),
		},
	}

	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return err
	}

	if raw, err := os.ReadFile(filePath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return err
		}
	}

	if s.data.Users == nil {
		s.data.Users = make(map[string]*User)
	}
	if s.data.Sessions == nil {
		s.data.Sessions = make(map[string]*Session)
	}
	if s.data.Activities == nil {
		s.data.Activities = make(map[string]*PlayerActivity)
	}
	if s.data.PracticeHistory == nil {
		s.data.PracticeHistory = make(map[string]map[string]PracticeRecord)
	}

	for _, u := range s.data.Users {
		ensureUserMaps(u)
	}

	changed := false
	if _, ok := s.data.Users["chienbinh"]; !ok {
		hashedUser, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
		u := newUser("chienbinh", string(hashedUser), false)
		u.Score = 1080
		u.CodeScore = 1060
		u.EXP = 300
		u.Wins = 3
		u.MatchesPlayed = 5
		u.CodeWins = 2
		u.CodeMatches = 3
		s.data.Users["chienbinh"] = u
		changed = true
	}
	if _, ok := s.data.Users["admin"]; !ok {
		hashedAdmin, _ := bcrypt.GenerateFromPassword([]byte("admin@2026"), bcrypt.DefaultCost)
		u := newUser("admin", string(hashedAdmin), true)
		u.Score = 1250
		u.CodeScore = 1200
		u.EXP = 900
		s.data.Users["admin"] = u
		changed = true
	}

	if len(s.data.Questions) == 0 {
		s.data.Questions = defaultQuestionBank()
		s.data.NextQuestionID = len(s.data.Questions) + 1
		changed = true
	}
	if s.data.NextQuestionID <= len(s.data.Questions) {
		maxID := 0
		for _, q := range s.data.Questions {
			if q.ID > maxID {
				maxID = q.ID
			}
		}
		s.data.NextQuestionID = maxID + 1
		changed = true
	}
	if s.data.NextMatchID <= len(s.data.Matches) {
		s.data.NextMatchID = len(s.data.Matches) + 1
		changed = true
	}
	if s.data.NextCodeDuelID <= len(s.data.CodeDuels) {
		s.data.NextCodeDuelID = len(s.data.CodeDuels) + 1
		changed = true
	}

	now := time.Now()
	for tok, sess := range s.data.Sessions {
		if now.After(sess.ExpiresAt) {
			delete(s.data.Sessions, tok)
			changed = true
		}
	}

	if changed || !fileExists(filePath) {
		if err := s.saveLocked(); err != nil {
			return err
		}
	}

	GlobalStore = s
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func newUser(username, passwordHash string, isAdmin bool) *User {
	now := time.Now().Format("15:04 02/01/2006")
	return &User{
		Username:            username,
		Password:            passwordHash,
		IsAdmin:             isAdmin,
		Score:               1000,
		CodeScore:           1000,
		EXP:                 0,
		CompletedMilestones: make(map[string]bool),
		CompletedMaps:       make(map[int]int),
		SolvedChallenges:    make(map[string]bool),
		CreatedAt:           now,
		LastLoginAt:         now,
	}
}

func ensureUserMaps(u *User) {
	if u.CompletedMilestones == nil {
		u.CompletedMilestones = make(map[string]bool)
	}
	if u.CompletedMaps == nil {
		u.CompletedMaps = make(map[int]int)
	}
	if u.SolvedChallenges == nil {
		u.SolvedChallenges = make(map[string]bool)
	}
	if u.Friends == nil {
		u.Friends = []string{}
	}
	if u.FriendRequestsIn == nil {
		u.FriendRequestsIn = []string{}
	}
	if u.FriendRequestsOut == nil {
		u.FriendRequestsOut = []string{}
	}
	if u.RoomInvites == nil {
		u.RoomInvites = []RoomInvite{}
	}
	if u.Score == 0 {
		u.Score = 1000
	}
	if u.CodeScore == 0 {
		u.CodeScore = 1000
	}
}

func cloneUser(u *User) User {
	cp := *u
	cp.CompletedMilestones = make(map[string]bool, len(u.CompletedMilestones))
	for k, v := range u.CompletedMilestones {
		cp.CompletedMilestones[k] = v
	}
	cp.CompletedMaps = make(map[int]int, len(u.CompletedMaps))
	for k, v := range u.CompletedMaps {
		cp.CompletedMaps[k] = v
	}
	cp.SolvedChallenges = make(map[string]bool, len(u.SolvedChallenges))
	for k, v := range u.SolvedChallenges {
		cp.SolvedChallenges[k] = v
	}
	cp.Friends = append([]string(nil), u.Friends...)
	cp.FriendRequestsIn = append([]string(nil), u.FriendRequestsIn...)
	cp.FriendRequestsOut = append([]string(nil), u.FriendRequestsOut...)
	cp.RoomInvites = append([]RoomInvite(nil), u.RoomInvites...)
	return cp
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func generateSecureToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ==================== AUTH & USERS ====================

func ValidatePasswordStrength(pw string) string {
	if len(pw) < 8 {
		return "Mật khẩu phải có tối thiểu 8 ký tự."
	}
	hasLower, hasUpper, hasDigit, hasSpecial := false, false, false, false
	for _, r := range pw {
		switch {
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= '0' && r <= '9':
			hasDigit = true
		default:
			hasSpecial = true
		}
	}
	if !hasLower || !hasUpper || !hasDigit || !hasSpecial {
		return "Mật khẩu cần gồm chữ hoa, chữ thường, số và ký tự đặc biệt (!@#$...)."
	}
	return ""
}

func (s *Store) RegisterUser(username, password, confirm string) error {
	username = strings.TrimSpace(username)
	if !usernameRegex.MatchString(username) {
		return errors.New("Tên tài khoản phải từ 3–24 ký tự (chỉ gồm chữ cái, số và dấu gạch dưới _).")
	}
	if password != confirm {
		return errors.New("Mật khẩu xác nhận không khớp.")
	}
	if msg := ValidatePasswordStrength(password); msg != "" {
		return errors.New(msg)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.EqualFold(username, "admin") {
		return errors.New("Tên tài khoản này không được phép đăng ký.")
	}
	for existing := range s.data.Users {
		if strings.EqualFold(existing, username) {
			return errors.New("Tên tài khoản này đã được sử dụng.")
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("Lỗi mã hóa mật khẩu.")
	}

	s.data.Users[username] = newUser(username, string(hash), false)
	return s.saveLocked()
}

func (s *Store) Authenticate(username, password string) (User, error) {
	username = strings.TrimSpace(username)
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return User{}, errors.New("Sai tài khoản hoặc mật khẩu.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)); err != nil {
		return User{}, errors.New("Sai tài khoản hoặc mật khẩu.")
	}
	u.LastLoginAt = time.Now().Format("15:04 02/01/2006")
	_ = s.saveLocked()
	return cloneUser(u), nil
}

func (s *Store) ChangePassword(username, oldPw, newPw, confirmPw string) error {
	if newPw != confirmPw {
		return errors.New("Mật khẩu mới và xác nhận không khớp.")
	}
	if msg := ValidatePasswordStrength(newPw); msg != "" {
		return errors.New(msg)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return errors.New("Không tìm thấy tài khoản.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(oldPw)); err != nil {
		return errors.New("Mật khẩu hiện tại không đúng.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPw), bcrypt.DefaultCost)
	if err != nil {
		return errors.New("Lỗi mã hóa mật khẩu.")
	}
	u.Password = string(hash)
	return s.saveLocked()
}

func (s *Store) CreateSession(username string) (string, time.Time) {
	token := generateSecureToken(24)
	exp := time.Now().Add(7 * 24 * time.Hour)

	s.mu.Lock()
	s.data.Sessions[token] = &Session{Username: username, ExpiresAt: exp}
	_ = s.saveLocked()
	s.mu.Unlock()
	return token, exp
}

func (s *Store) GetSessionUsername(token string) string {
	if token == "" {
		return ""
	}
	s.mu.RLock()
	sess, ok := s.data.Sessions[token]
	if !ok {
		s.mu.RUnlock()
		return ""
	}
	if time.Now().After(sess.ExpiresAt) {
		s.mu.RUnlock()
		s.DeleteSession(token)
		return ""
	}
	username := sess.Username
	_, exists := s.data.Users[username]
	s.mu.RUnlock()
	if !exists {
		return ""
	}
	return username
}

func (s *Store) DeleteSession(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	if _, ok := s.data.Sessions[token]; ok {
		delete(s.data.Sessions, token)
		_ = s.saveLocked()
	}
	s.mu.Unlock()
}

func (s *Store) GetUser(username string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.data.Users[username]
	if !ok {
		return User{}, false
	}
	return cloneUser(u), true
}

func (s *Store) GetLeaderboard() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]User, 0, len(s.data.Users))
	for _, u := range s.data.Users {
		cp := cloneUser(u)
		cp.Password = ""
		list = append(list, cp)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		if list[i].EXP != list[j].EXP {
			return list[i].EXP > list[j].EXP
		}
		return list[i].Username < list[j].Username
	})
	return list
}

func (s *Store) GetCodeLeaderboard() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]User, 0, len(s.data.Users))
	for _, u := range s.data.Users {
		cp := cloneUser(u)
		cp.Password = ""
		if cp.CodeScore == 0 {
			cp.CodeScore = 1000
		}
		list = append(list, cp)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CodeScore != list[j].CodeScore {
			return list[i].CodeScore > list[j].CodeScore
		}
		if list[i].CodeWins != list[j].CodeWins {
			return list[i].CodeWins > list[j].CodeWins
		}
		if len(list[i].SolvedChallenges) != len(list[j].SolvedChallenges) {
			return len(list[i].SolvedChallenges) > len(list[j].SolvedChallenges)
		}
		return list[i].Username < list[j].Username
	})
	return list
}

// ==================== PLAYER ACTIVITY TRACKING (CODEQUEST 4.0) ====================

func (s *Store) TrackPlayer(username, action, status string) {
	if username == "" || username == "admin" {
		return
	}
	nowStr := time.Now().Format("15:04:05 02/01/2006")
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.data.Activities[username]
	if !ok {
		p = &PlayerActivity{Username: username, LastExitTime: "Chưa thoát", History: []ActivityLog{}}
		s.data.Activities[username] = p
	}
	p.IsOnline = true
	p.CurrentAction = action
	p.LastActive = nowStr
	p.Status = status
	p.History = append([]ActivityLog{{Time: nowStr, Action: action, Status: status}}, p.History...)
	if len(p.History) > 100 {
		p.History = p.History[:100]
	}
	_ = s.saveLocked()
}

func (s *Store) TrackPlayerExit(username, reason string) {
	if username == "" || username == "admin" {
		return
	}
	nowStr := time.Now().Format("15:04:05 02/01/2006")
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.data.Activities[username]
	if !ok {
		p = &PlayerActivity{Username: username, History: []ActivityLog{}}
		s.data.Activities[username] = p
	}
	p.IsOnline = false
	p.CurrentAction = reason
	p.LastActive = nowStr
	p.LastExitTime = nowStr
	p.Status = "Đã thoát game (Offline)"
	p.History = append([]ActivityLog{{Time: nowStr, Action: reason, Status: "Đã thoát trò chơi"}}, p.History...)
	if len(p.History) > 100 {
		p.History = p.History[:100]
	}
	_ = s.saveLocked()
}

func (s *Store) CheckOfflinePlayers() {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	for _, p := range s.data.Activities {
		if p.IsOnline {
			lastTime, err := time.ParseInLocation("15:04:05 02/01/2006", p.LastActive, time.Local)
			if err == nil && now.Sub(lastTime) > 2*time.Minute {
				nowStr := now.Format("15:04:05 02/01/2006")
				p.IsOnline = false
				p.LastExitTime = nowStr
				p.Status = "Đã thoát game (Offline)"
				p.CurrentAction = "Ngắt kết nối / Đóng trình duyệt"
				p.History = append([]ActivityLog{{
					Time:   nowStr,
					Action: "Hệ thống phát hiện người chơi đã đóng tab",
					Status: "Đã thoát trò chơi",
				}}, p.History...)
				if len(p.History) > 100 {
					p.History = p.History[:100]
				}
				changed = true
			}
		}
	}
	if changed {
		_ = s.saveLocked()
	}
}

func (s *Store) ListActivities() []*PlayerActivity {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]*PlayerActivity, 0, len(s.data.Activities))
	for _, a := range s.data.Activities {
		cp := *a
		cp.History = append([]ActivityLog(nil), a.History...)
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsOnline != out[j].IsOnline {
			return out[i].IsOnline
		}
		return out[i].LastActive > out[j].LastActive
	})
	return out
}

// ==================== PROGRESS, MILESTONES & TEAM MATCHES ====================

func (s *Store) CompleteMilestone(username, milestoneID string) (int, int, bool) {
	if username == "" || milestoneID == "" {
		return 0, 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return 0, 0, false
	}
	ensureUserMaps(u)
	isNew := !u.CompletedMilestones[milestoneID]
	u.CompletedMilestones[milestoneID] = true
	if isNew {
		u.EXP += 100
		u.Score += 15
	}
	_ = s.saveLocked()
	return u.EXP, u.Score, isNew
}

func (s *Store) CompleteMap(username string, mapID, score int) (int, bool) {
	if username == "" || mapID < 1 || mapID > 10 {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return 0, false
	}
	ensureUserMaps(u)
	prev, existed := u.CompletedMaps[mapID]
	if !existed {
		u.Score += 25
		u.EXP += 150
	}
	if score > prev {
		u.CompletedMaps[mapID] = score
	}
	_ = s.saveLocked()
	return u.Score, !existed
}

func (s *Store) SolveChallenge(username, challengeID string) (int, bool) {
	if username == "" || challengeID == "" {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return 0, false
	}
	ensureUserMaps(u)
	isNew := !u.SolvedChallenges[challengeID]
	u.SolvedChallenges[challengeID] = true
	if isNew {
		u.Score += 20
		u.CodeScore += 15
		u.EXP += 100
	}
	_ = s.saveLocked()
	return u.Score, isNew
}

type TeamMatchParticipant struct {
	Username string
	Team     string // "BLUE" or "RED"
	Score    int
}

func (s *Store) RecordTeamMatch(roomID, mode string, blueScore, redScore int, participants []TeamMatchParticipant) MatchRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	winnerTeam := "DRAW"
	if blueScore > redScore {
		winnerTeam = "BLUE"
	} else if redScore > blueScore {
		winnerTeam = "RED"
	}

	sort.Slice(participants, func(i, j int) bool {
		if participants[i].Score != participants[j].Score {
			return participants[i].Score > participants[j].Score
		}
		return participants[i].Username < participants[j].Username
	})

	mvp := ""
	if len(participants) > 0 {
		mvp = participants[0].Username
	}
	isRanked := len(participants) >= 2 && mode != "solo"
	nowStr := time.Now().Format("15:04:05 02/01/2006")

	results := make([]MatchPlayerResult, 0, len(participants))
	for _, p := range participants {
		res := MatchPlayerResult{
			Username: p.Username,
			Team:     p.Team,
			Score:    p.Score,
		}
		if u, ok := s.data.Users[p.Username]; ok {
			ensureUserMaps(u)
			u.TotalPoints += p.Score
			if isRanked {
				u.MatchesPlayed++
				delta := 5
				if winnerTeam == p.Team {
					u.Wins++
					delta = 25 + int(math.Min(15, float64(p.Score)/500.0))
					if p.Username == mvp {
						delta += 5
					}
				} else if winnerTeam != "DRAW" {
					u.Losses++
					delta = -15
				}
				u.Score += delta
				if u.Score < 800 {
					u.Score = 800
				}
				res.EloDelta = delta
				res.NewElo = u.Score
			} else {
				res.NewElo = u.Score
			}
		}

		// Update PlayerActivity TotalScore & log
		if p.Username != "" && p.Username != "admin" {
			act, exists := s.data.Activities[p.Username]
			if !exists {
				act = &PlayerActivity{Username: p.Username, LastExitTime: "Chưa thoát", History: []ActivityLog{}}
				s.data.Activities[p.Username] = act
			}
			act.TotalScore += p.Score
			act.LastActive = nowStr
			act.History = append([]ActivityLog{{
				Time:   nowStr,
				Action: fmt.Sprintf("Hoàn thành Đấu Trường %s (+%d PTS)", strings.ToUpper(mode), p.Score),
				Status: fmt.Sprintf("Tổng điểm: %d PTS", act.TotalScore),
			}}, act.History...)
			if len(act.History) > 100 {
				act.History = act.History[:100]
			}
		}

		results = append(results, res)
	}

	rec := MatchRecord{
		ID:         s.data.NextMatchID,
		RoomID:     roomID,
		Mode:       mode,
		BlueScore:  blueScore,
		RedScore:   redScore,
		WinnerTeam: winnerTeam,
		MVP:        mvp,
		Players:    results,
		PlayedAt:   time.Now().Format("15:04 02/01/2006"),
	}
	s.data.NextMatchID++
	s.data.Matches = append([]MatchRecord{rec}, s.data.Matches...)
	if len(s.data.Matches) > 100 {
		s.data.Matches = s.data.Matches[:100]
	}
	_ = s.saveLocked()
	return rec
}

func (s *Store) GetUserMatches(username string, limit int) []MatchRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := []MatchRecord{}
	for _, m := range s.data.Matches {
		for _, p := range m.Players {
			if p.Username == username {
				out = append(out, m)
				break
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Store) GetRecentMatches(limit int) []MatchRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.data.Matches) <= limit {
		cp := make([]MatchRecord, len(s.data.Matches))
		copy(cp, s.data.Matches)
		return cp
	}
	cp := make([]MatchRecord, limit)
	copy(cp, s.data.Matches[:limit])
	return cp
}

// ==================== PRACTICE HISTORY ====================

func (s *Store) SavePracticeRecord(username string, rec PracticeRecord) {
	if username == "" || strings.TrimSpace(rec.Question) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.data.PracticeHistory[username] == nil {
		s.data.PracticeHistory[username] = make(map[string]PracticeRecord)
	}
	key := strings.ToLower(strings.TrimSpace(rec.Question))
	rec.Key = key
	if rec.Timestamp == "" {
		rec.Timestamp = time.Now().Format("15:04 02/01/2006")
	}
	if rec.TimestampRaw == 0 {
		rec.TimestampRaw = time.Now().UnixMilli()
	}
	s.data.PracticeHistory[username][key] = rec
	_ = s.saveLocked()
}

func (s *Store) GetPracticeHistory(username string) []PracticeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m := s.data.PracticeHistory[username]
	list := make([]PracticeRecord, 0, len(m))
	for _, v := range m {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].TimestampRaw > list[j].TimestampRaw
	})
	return list
}

func (s *Store) ClearPracticeHistory(username string) {
	if username == "" {
		return
	}
	s.mu.Lock()
	delete(s.data.PracticeHistory, username)
	_ = s.saveLocked()
	s.mu.Unlock()
}

// ==================== QUESTION BANK CRUD ====================

func (s *Store) ListQuestions(topic string) []QuestionItem {
	s.mu.RLock()
	defer s.mu.RUnlock()

	topic = strings.ToLower(strings.TrimSpace(topic))
	out := make([]QuestionItem, 0, len(s.data.Questions))
	for _, q := range s.data.Questions {
		if topic == "" || topic == "all" || strings.EqualFold(q.Topic, topic) {
			cp := q
			cp.Options = append([]string(nil), q.Options...)
			out = append(out, cp)
		}
	}
	return out
}

func (s *Store) AddQuestion(q QuestionItem) (QuestionItem, error) {
	if strings.TrimSpace(q.Question) == "" || len(q.Options) < 2 || q.Ans < 0 || q.Ans >= len(q.Options) {
		return QuestionItem{}, errors.New("Dữ liệu câu hỏi không hợp lệ.")
	}
	if q.Topic == "" {
		q.Topic = "basic"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q.ID = s.data.NextQuestionID
	s.data.NextQuestionID++
	s.data.Questions = append(s.data.Questions, q)
	if err := s.saveLocked(); err != nil {
		return QuestionItem{}, err
	}
	return q, nil
}

func (s *Store) UpdateQuestion(q QuestionItem) error {
	if strings.TrimSpace(q.Question) == "" || len(q.Options) < 2 || q.Ans < 0 || q.Ans >= len(q.Options) {
		return errors.New("Dữ liệu câu hỏi không hợp lệ.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Questions {
		if s.data.Questions[i].ID == q.ID {
			if q.Topic == "" {
				q.Topic = s.data.Questions[i].Topic
			}
			s.data.Questions[i] = q
			return s.saveLocked()
		}
	}
	return errors.New("Không tìm thấy câu hỏi.")
}

func (s *Store) DeleteQuestion(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Questions {
		if s.data.Questions[i].ID == id {
			s.data.Questions = append(s.data.Questions[:i], s.data.Questions[i+1:]...)
			return s.saveLocked()
		}
	}
	return errors.New("Không tìm thấy câu hỏi.")
}

// ==================== ADMIN USER OPS ====================

func (s *Store) AdminResetUserScore(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.data.Users[username]
	if !ok {
		return errors.New("Không tìm thấy tài khoản.")
	}
	u.Score = 1000
	u.Wins = 0
	u.Losses = 0
	u.MatchesPlayed = 0
	u.TotalPoints = 0
	return s.saveLocked()
}

func (s *Store) AdminToggleRole(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if username == "admin" {
		return errors.New("Không thể đổi quyền tài khoản admin gốc.")
	}
	u, ok := s.data.Users[username]
	if !ok {
		return errors.New("Không tìm thấy tài khoản.")
	}
	u.IsAdmin = !u.IsAdmin
	return s.saveLocked()
}

func (s *Store) AdminDeleteUser(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if username == "admin" {
		return errors.New("Không thể xóa tài khoản admin gốc.")
	}
	if _, ok := s.data.Users[username]; !ok {
		return errors.New("Không tìm thấy tài khoản.")
	}
	delete(s.data.Users, username)
	for tok, sess := range s.data.Sessions {
		if sess.Username == username {
			delete(s.data.Sessions, tok)
		}
	}
	return s.saveLocked()
}

// ==================== FRIENDS & ROOM INVITES ====================

func sliceContains(arr []string, target string) bool {
	for _, v := range arr {
		if v == target {
			return true
		}
	}
	return false
}

func sliceRemove(arr []string, target string) []string {
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if v != target {
			out = append(out, v)
		}
	}
	return out
}

type FriendCard struct {
	Username      string `json:"username"`
	Score         int    `json:"score"`
	EXP           int    `json:"exp"`
	Wins          int    `json:"wins"`
	IsOnline      bool   `json:"isOnline"`
	CurrentAction string `json:"currentAction"`
	Relation      string `json:"relation"` // "friend", "sent", "incoming", "none"
}

func (s *Store) buildFriendCardLocked(viewer, target string) FriendCard {
	u := s.data.Users[target]
	act := s.data.Activities[target]
	isOn := false
	action := "Offline"
	if act != nil {
		isOn = act.IsOnline
		action = act.CurrentAction
	}
	rel := "none"
	if vu, ok := s.data.Users[viewer]; ok {
		if sliceContains(vu.Friends, target) {
			rel = "friend"
		} else if sliceContains(vu.FriendRequestsOut, target) {
			rel = "sent"
		} else if sliceContains(vu.FriendRequestsIn, target) {
			rel = "incoming"
		}
	}
	return FriendCard{
		Username:      u.Username,
		Score:         u.Score,
		EXP:           u.EXP,
		Wins:          u.Wins,
		IsOnline:      isOn,
		CurrentAction: action,
		Relation:      rel,
	}
}

func (s *Store) SearchUsersForFriend(viewer, query string) []FriendCard {
	query = strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()

	res := []FriendCard{}
	for name := range s.data.Users {
		if name == viewer {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			res = append(res, s.buildFriendCardLocked(viewer, name))
		}
	}
	sort.Slice(res, func(i, j int) bool {
		if res[i].IsOnline != res[j].IsOnline {
			return res[i].IsOnline
		}
		return res[i].Score > res[j].Score
	})
	if len(res) > 30 {
		res = res[:30]
	}
	return res
}

func (s *Store) GetFriendsOverview(username string) (friends []FriendCard, incoming []FriendCard, outgoing []FriendCard, invites []RoomInvite) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.data.Users[username]
	if !ok {
		return []FriendCard{}, []FriendCard{}, []FriendCard{}, []RoomInvite{}
	}
	friends = make([]FriendCard, 0, len(u.Friends))
	for _, fn := range u.Friends {
		if _, exists := s.data.Users[fn]; exists {
			friends = append(friends, s.buildFriendCardLocked(username, fn))
		}
	}
	sort.Slice(friends, func(i, j int) bool {
		if friends[i].IsOnline != friends[j].IsOnline {
			return friends[i].IsOnline
		}
		return friends[i].Score > friends[j].Score
	})

	incoming = make([]FriendCard, 0, len(u.FriendRequestsIn))
	for _, fn := range u.FriendRequestsIn {
		if _, exists := s.data.Users[fn]; exists {
			incoming = append(incoming, s.buildFriendCardLocked(username, fn))
		}
	}
	outgoing = make([]FriendCard, 0, len(u.FriendRequestsOut))
	for _, fn := range u.FriendRequestsOut {
		if _, exists := s.data.Users[fn]; exists {
			outgoing = append(outgoing, s.buildFriendCardLocked(username, fn))
		}
	}
	invites = append([]RoomInvite(nil), u.RoomInvites...)
	return
}

func (s *Store) SendFriendRequest(from, to string) error {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" || from == to {
		return errors.New("Không thể tự kết bạn với chính mình.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	uFrom, ok1 := s.data.Users[from]
	uTo, ok2 := s.data.Users[to]
	if !ok1 || !ok2 {
		return errors.New("Không tìm thấy người chơi này.")
	}
	ensureUserMaps(uFrom)
	ensureUserMaps(uTo)

	if sliceContains(uFrom.Friends, to) {
		return errors.New("Hai bạn đã là bạn bè rồi.")
	}
	// If target already sent us a request, auto-accept!
	if sliceContains(uFrom.FriendRequestsIn, to) {
		uFrom.FriendRequestsIn = sliceRemove(uFrom.FriendRequestsIn, to)
		uTo.FriendRequestsOut = sliceRemove(uTo.FriendRequestsOut, from)
		uFrom.Friends = append(uFrom.Friends, to)
		uTo.Friends = append(uTo.Friends, from)
		return s.saveLocked()
	}
	if sliceContains(uFrom.FriendRequestsOut, to) {
		return errors.New("Bạn đã gửi lời mời kết bạn cho người này rồi.")
	}
	uFrom.FriendRequestsOut = append(uFrom.FriendRequestsOut, to)
	uTo.FriendRequestsIn = append(uTo.FriendRequestsIn, from)
	return s.saveLocked()
}

func (s *Store) RespondFriendRequest(username, requester string, accept bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	uMe, ok1 := s.data.Users[username]
	uReq, ok2 := s.data.Users[requester]
	if !ok1 || !ok2 {
		return errors.New("Không tìm thấy người dùng.")
	}
	ensureUserMaps(uMe)
	ensureUserMaps(uReq)

	if !sliceContains(uMe.FriendRequestsIn, requester) {
		return errors.New("Lời mời kết bạn không còn tồn tại.")
	}
	uMe.FriendRequestsIn = sliceRemove(uMe.FriendRequestsIn, requester)
	uReq.FriendRequestsOut = sliceRemove(uReq.FriendRequestsOut, username)
	if accept {
		if !sliceContains(uMe.Friends, requester) {
			uMe.Friends = append(uMe.Friends, requester)
		}
		if !sliceContains(uReq.Friends, username) {
			uReq.Friends = append(uReq.Friends, username)
		}
	}
	return s.saveLocked()
}

func (s *Store) RemoveFriend(username, target string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	uMe, ok1 := s.data.Users[username]
	uOther, ok2 := s.data.Users[target]
	if !ok1 || !ok2 {
		return errors.New("Không tìm thấy người dùng.")
	}
	uMe.Friends = sliceRemove(uMe.Friends, target)
	uOther.Friends = sliceRemove(uOther.Friends, username)
	uMe.FriendRequestsOut = sliceRemove(uMe.FriendRequestsOut, target)
	uOther.FriendRequestsIn = sliceRemove(uOther.FriendRequestsIn, username)
	return s.saveLocked()
}

func (s *Store) SendRoomInvite(from, to, roomType, roomCode, mode string) error {
	if from == "" || to == "" || roomCode == "" {
		return errors.New("Thiếu thông tin lời mời phòng.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	uTo, ok := s.data.Users[to]
	if !ok {
		return errors.New("Không tìm thấy người nhận.")
	}
	ensureUserMaps(uTo)
	inv := RoomInvite{
		ID:        generateSecureToken(6),
		From:      from,
		RoomType:  roomType,
		RoomCode:  strings.ToUpper(strings.TrimSpace(roomCode)),
		Mode:      mode,
		CreatedAt: time.Now().Format("15:04 02/01"),
	}
	// Replace previous invite from same sender to same room
	filtered := make([]RoomInvite, 0, len(uTo.RoomInvites)+1)
	filtered = append(filtered, inv)
	for _, old := range uTo.RoomInvites {
		if !(old.From == from && old.RoomCode == inv.RoomCode) {
			filtered = append(filtered, old)
		}
	}
	if len(filtered) > 15 {
		filtered = filtered[:15]
	}
	uTo.RoomInvites = filtered
	return s.saveLocked()
}

func (s *Store) DismissRoomInvite(username, inviteID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.data.Users[username]
	if !ok {
		return
	}
	out := make([]RoomInvite, 0, len(u.RoomInvites))
	for _, inv := range u.RoomInvites {
		if inv.ID != inviteID {
			out = append(out, inv)
		}
	}
	u.RoomInvites = out
	_ = s.saveLocked()
}

// ==================== 1v1 CODE DUEL HISTORY ====================

func (s *Store) RecordCodeDuelMatch(roomCode, problemID, problemTitle, winner string, players []CodeDuelPlayerRecord) CodeDuelRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	isRanked := len(players) >= 2
	for i := range players {
		p := &players[i]
		if u, ok := s.data.Users[p.Username]; ok {
			ensureUserMaps(u)
			if isRanked {
				u.CodeMatches++
				delta := 0
				if winner == p.Username {
					u.CodeWins++
					delta = 30
					u.EXP += 150
				} else if winner != "DRAW" && winner != "" {
					u.CodeLosses++
					delta = -15
					u.EXP += 50
				} else {
					delta = 5
					u.EXP += 80
				}
				u.CodeScore += delta
				if u.CodeScore < 800 {
					u.CodeScore = 800
				}
				p.EloDelta = delta
				p.NewElo = u.CodeScore
			} else {
				p.NewElo = u.CodeScore
			}
		}
	}

	rec := CodeDuelRecord{
		ID:           s.data.NextCodeDuelID,
		RoomCode:     roomCode,
		ProblemID:    problemID,
		ProblemTitle: problemTitle,
		Winner:       winner,
		Players:      players,
		PlayedAt:     time.Now().Format("15:04 02/01/2006"),
	}
	s.data.NextCodeDuelID++
	s.data.CodeDuels = append([]CodeDuelRecord{rec}, s.data.CodeDuels...)
	if len(s.data.CodeDuels) > 50 {
		s.data.CodeDuels = s.data.CodeDuels[:50]
	}
	_ = s.saveLocked()
	return rec
}

func (s *Store) GetRecentCodeDuels(limit int) []CodeDuelRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.data.CodeDuels) {
		limit = len(s.data.CodeDuels)
	}
	out := make([]CodeDuelRecord, limit)
	copy(out, s.data.CodeDuels[:limit])
	return out
}

func (s *Store) GetUserCodeDuels(username string, limit int) []CodeDuelRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []CodeDuelRecord{}
	for _, m := range s.data.CodeDuels {
		for _, p := range m.Players {
			if p.Username == username {
				out = append(out, m)
				break
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// ==================== DEFAULT 30 PYTHON QUESTIONS ====================

func defaultQuestionBank() []QuestionItem {
	return []QuestionItem{
		{ID: 1, Topic: "basic", Question: "Hàm type(10 / 2) trong Python trả về kiểu dữ liệu nào?", Code: "print(type(10 / 2))", Options: []string{"<class 'int'>", "<class 'float'>", "<class 'double'>", "<class 'number'>"}, Ans: 1, Exp: "Toán tử '/' trong Python 3 luôn trả về số thực float (10 / 2 = 5.0)."},
		{ID: 2, Topic: "basic", Question: "Kết quả của phép toán 2 ** 3 ** 2 trong Python là bao nhiêu?", Code: "print(2 ** 3 ** 2)", Options: []string{"64", "512", "36", "256"}, Ans: 1, Exp: "Toán tử lũy thừa '**' tính từ phải sang trái: 3 ** 2 = 9, sau đó 2 ** 9 = 512."},
		{ID: 3, Topic: "basic", Question: "Giá trị nào sau đây được Python đánh giá là Falsy?", Code: "# Kiểm tra bool(x)", Options: []string{"[] (List rỗng)", "[0]", "'False'", "1"}, Ans: 0, Exp: "Trong Python, tập hợp rỗng [], {}, (), chuỗi rỗng '', số 0 và None đều là Falsy."},
		{ID: 4, Topic: "basic", Question: "Kết quả của phép chia lấy phần nguyên -7 // 2 là gì?", Code: "print(-7 // 2)", Options: []string{"-3", "-4", "-3.5", "3"}, Ans: 1, Exp: "Toán tử '//' làm tròn xuống (floor division), nên -3.5 thành -4."},
		{ID: 5, Topic: "basic", Question: "Biểu thức bool('0') trong Python cho kết quả nào?", Code: "print(bool('0'))", Options: []string{"False", "True", "0", "Lỗi TypeError"}, Ans: 1, Exp: "Chuỗi '0' khác rỗng nên bool('0') luôn trả về True."},
		{ID: 6, Topic: "basic", Question: "Tên biến nào sau đây HỢP LỆ trong Python?", Code: "# Quy tắc đặt tên biến", Options: []string{"2fast", "user-name", "_py_2026", "lambda"}, Ans: 2, Exp: "Tên biến được bắt đầu bằng chữ cái hoặc '_', không bắt đầu bằng số và không trùng từ khóa."},
		{ID: 7, Topic: "control", Question: "Khối lệnh nào luôn luôn được thực thi dù có ngoại lệ hay không?", Code: "try:\n    x = 1 / 0\nexcept ZeroDivisionError:\n    pass", Options: []string{"else", "finally", "catch", "defer"}, Ans: 1, Exp: "Khối lệnh 'finally:' luôn thực thi cuối cùng trong try-except."},
		{ID: 8, Topic: "control", Question: "Đoạn mã dưới đây in ra bao nhiêu dòng?", Code: "for i in range(2, 10, 3):\n    print(i)", Options: []string{"2 dòng", "3 dòng", "4 dòng", "8 dòng"}, Ans: 1, Exp: "range(2, 10, 3) sinh ra 3 giá trị: 2, 5, 8."},
		{ID: 9, Topic: "control", Question: "Khi nào khối 'else' đi kèm vòng lặp 'for' được chạy?", Code: "for x in nums:\n    if x == 0: break\nelse:\n    print('OK')", Options: []string{"Khi gặp break", "Khi vòng lặp kết thúc bình thường không gặp break", "Luôn luôn chạy", "Cú pháp sai"}, Ans: 1, Exp: "Khối else của for/while chạy khi vòng lặp kết thúc tự nhiên không bị ngắt bởi break."},
		{ID: 10, Topic: "control", Question: "Từ khóa 'pass' trong Python có tác dụng gì?", Code: "def todo():\n    pass", Options: []string{"Thoát hàm", "Bỏ qua lần lặp", "Lệnh rỗng giữ chỗ cú pháp", "Bỏ qua lỗi"}, Ans: 2, Exp: "'pass' là lệnh rỗng (no-op) giữ chỗ cú pháp hợp lệ."},
		{ID: 11, Topic: "data", Question: "Kết quả của cú pháp cắt lát (List Slicing) sau là gì?", Code: "arr = [10, 20, 30, 40, 50]\nprint(arr[1:4])", Options: []string{"[20, 30, 40]", "[10, 20, 30]", "[20, 30, 40, 50]", "[30, 40]"}, Ans: 0, Exp: "arr[1:4] lấy từ chỉ số 1 đến trước chỉ số 4, tức [20, 30, 40]."},
		{ID: 12, Topic: "data", Question: "Cấu trúc dữ liệu nào là Immutable (Bất biến) trong Python?", Code: "# Không thể chỉnh sửa sau khi tạo", Options: []string{"List", "Tuple", "Dictionary", "Set"}, Ans: 1, Exp: "Tuple là kiểu bất biến (immutable), không thể sửa phần tử sau khi khởi tạo."},
		{ID: 13, Topic: "data", Question: "Phương thức nào lấy giá trị theo Key an toàn không gây KeyError?", Code: "d = {'score': 100}", Options: []string{"d.fetch('score')", "d.find('score')", "d.get('score')", "d.search('score')"}, Ans: 2, Exp: "dict.get() trả về None (hoặc default) nếu không tìm thấy key."},
		{ID: 14, Topic: "data", Question: "Phương thức nào thêm một phần tử vào cuối List?", Code: "nums = [1, 2, 3]\nnums.____(4)", Options: []string{"push(4)", "add(4)", "append(4)", "insert(4)"}, Ans: 2, Exp: "list.append(x) chèn phần tử x vào cuối danh sách."},
		{ID: 15, Topic: "data", Question: "Kết quả in ra màn hình của đoạn mã dưới đây là gì?", Code: "s = {1, 2, 2, 3, 3, 3}\nprint(len(s))", Options: []string{"6", "3", "2", "Lỗi cú pháp"}, Ans: 1, Exp: "Set tự động loại bỏ phần tử trùng lặp nên s chỉ còn {1, 2, 3} có độ dài 3."},
		{ID: 16, Topic: "data", Question: "Kết quả của đoạn code đảo ngược chuỗi sau là gì?", Code: "s = 'Python'\nprint(s[::-1])", Options: []string{"'Python'", "'nohtyP'", "'Pto'", "Lỗi IndexError"}, Ans: 1, Exp: "Bước nhảy -1 duyệt chuỗi từ cuối về đầu -> 'nohtyP'."},
		{ID: 17, Topic: "data", Question: "Kiểu dữ liệu của biến x trong câu lệnh x = {} là gì?", Code: "x = {}\nprint(type(x))", Options: []string{"<class 'set'>", "<class 'dict'>", "<class 'tuple'>", "<class 'list'>"}, Ans: 1, Exp: "{} là Dictionary rỗng; tạo Set rỗng phải dùng set()."},
		{ID: 18, Topic: "data", Question: "Đoạn code dưới đây in ra kết quả gì?", Code: "a = [1, 2]\nb = a\nb.append(3)\nprint(len(a))", Options: []string{"2", "3", "Lỗi", "None"}, Ans: 1, Exp: "b = a sao chép tham chiếu tới cùng List nên sửa b cũng đổi a."},
		{ID: 19, Topic: "functions", Question: "Từ khóa nào khai báo hàm vô danh (Anonymous Function)?", Code: "f = ____ x: x * 2\nprint(f(5))", Options: []string{"def", "func", "lambda", "arrow"}, Ans: 2, Exp: "Từ khóa 'lambda' dùng để tạo hàm vô danh ngắn gọn trên 1 dòng."},
		{ID: 20, Topic: "functions", Question: "Trong def f(*args, **kwargs), kiểu của args và kwargs là gì?", Code: "def f(*args, **kwargs):\n    return type(args), type(kwargs)", Options: []string{"list và dict", "tuple và dict", "tuple và set", "list và tuple"}, Ans: 1, Exp: "*args gom tham số vị trí thành tuple; **kwargs gom tham số từ khóa thành dict."},
		{ID: 21, Topic: "functions", Question: "Hàm Python không có câu lệnh return sẽ trả về gì?", Code: "def say_hi():\n    print('Hi')\nprint(say_hi())", Options: []string{"0", "False", "None", "''"}, Ans: 2, Exp: "Hàm không có return rõ ràng luôn mặc định trả về None."},
		{ID: 22, Topic: "oop", Question: "Phương thức đặc biệt nào chạy tự động khi khởi tạo đối tượng?", Code: "class Hero:\n    def ____(self, name):\n        self.name = name", Options: []string{"__start__", "__init__", "__create__", "__constructor__"}, Ans: 1, Exp: "__init__ là phương thức khởi tạo thuộc tính cho đối tượng mới."},
		{ID: 23, Topic: "oop", Question: "Hàm nào kiểm tra đối tượng có thuộc một Class hay lớp con không?", Code: "isinstance(obj, MyClass)", Options: []string{"typeof()", "isinstance()", "isclass()", "inherits()"}, Ans: 1, Exp: "isinstance(obj, cls) trả về True nếu obj thuộc cls hoặc lớp con của cls."},
		{ID: 24, Topic: "oop", Question: "Phương thức nào quyết định chuỗi hiển thị khi gọi print(obj)?", Code: "class Card:\n    def ____(self):\n        return 'Ace'", Options: []string{"__print__", "__text__", "__str__", "__show__"}, Ans: 2, Exp: "__str__ trả về chuỗi mô tả khi gọi str(obj) hoặc print(obj)."},
		{ID: 25, Topic: "advanced", Question: "Kết quả của List Comprehension sau là gì?", Code: "res = [x * 2 for x in range(4) if x % 2 == 1]\nprint(res)", Options: []string{"[0, 2, 4, 6]", "[2, 6]", "[1, 3]", "[0, 4]"}, Ans: 1, Exp: "Các số lẻ trong range(4) là 1 và 3 -> nhân đôi được [2, 6]."},
		{ID: 26, Topic: "advanced", Question: "Từ khóa nào biến hàm thành Generator sinh giá trị lười (lazy)?", Code: "def gen():\n    ____ 1\n    ____ 2", Options: []string{"return", "async", "yield", "emit"}, Ans: 2, Exp: "'yield' tạm dừng hàm và trả từng phần tử khi gọi next(), tiết kiệm RAM."},
		{ID: 27, Topic: "advanced", Question: "Độ phức tạp trung bình của phép 'x in my_set' là bao nhiêu?", Code: "my_set = {10, 20, 30, 40}\nprint(30 in my_set)", Options: []string{"O(1)", "O(log n)", "O(n)", "O(n²)"}, Ans: 0, Exp: "Set và Dict dùng Hash Table nên tra cứu trung bình O(1)."},
		{ID: 28, Topic: "advanced", Question: "Lệnh chờ 1s KHÔNG nghẽn Event Loop trong hàm async?", Code: "async def task():\n    await ____", Options: []string{"time.sleep(1)", "asyncio.sleep(1)", "thread.wait(1)", "os.pause(1)"}, Ans: 1, Exp: "asyncio.sleep(1) nhường điều khiển cho Event Loop thay vì chặn luồng."},
		{ID: 29, Topic: "advanced", Question: "Chế độ mở file nào ghi nối tiếp vào cuối mà không xóa dữ liệu cũ?", Code: "with open('log.txt', ____) as f:\n    f.write('line\\n')", Options: []string{"'w'", "'r'", "'a'", "'x'"}, Ans: 2, Exp: "Chế độ 'a' (append) ghi nối tiếp vào cuối file."},
		{ID: 30, Topic: "advanced", Question: "Decorator @staticmethod trong Python Class có đặc điểm gì?", Code: "class Math:\n    @staticmethod\n    def add(a, b): return a + b", Options: []string{"Bắt buộc nhận self", "Bắt buộc nhận cls", "Không nhận tự động self hay cls", "Không gọi được qua Class"}, Ans: 2, Exp: "@staticmethod là hàm tiện ích không nhận tham số ẩn self hay cls."},
	}
}
