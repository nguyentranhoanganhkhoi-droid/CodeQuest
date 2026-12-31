package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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

type User struct {
	Username         string          `json:"username"`
	Password         string          `json:"password"`
	IsAdmin          bool            `json:"isAdmin"`
	Score            int             `json:"score"` // Elo rating (starts at 1000)
	Wins             int             `json:"wins"`
	Losses           int             `json:"losses"`
	MatchesPlayed    int             `json:"matchesPlayed"`
	TotalPoints      int             `json:"totalPoints"`
	CompletedLessons map[int]bool    `json:"completedLessons"`
	CompletedMaps    map[int]int     `json:"completedMaps"` // mapID -> best score
	SolvedChallenges map[string]bool `json:"solvedChallenges"`
	CreatedAt        string          `json:"createdAt"`
	LastLoginAt      string          `json:"lastLoginAt"`
}

type Session struct {
	Username  string    `json:"username"`
	ExpiresAt time.Time `json:"expiresAt"`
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
	Score    int    `json:"score"`
	EloDelta int    `json:"eloDelta"`
	NewElo   int    `json:"newElo"`
}

type MatchRecord struct {
	ID         int                 `json:"id"`
	RoomCode   string              `json:"roomCode"`
	Mode       string              `json:"mode"`
	Topic      string              `json:"topic"`
	TotalRound int                 `json:"totalRounds"`
	Winner     string              `json:"winner"`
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

type DBData struct {
	Users           map[string]*User                     `json:"users"`
	Sessions        map[string]*Session                  `json:"sessions"`
	Questions       []QuestionItem                       `json:"questions"`
	NextQuestionID  int                                  `json:"nextQuestionId"`
	Matches         []MatchRecord                        `json:"matches"`
	NextMatchID     int                                  `json:"nextMatchId"`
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
			Questions:       []QuestionItem{},
			NextQuestionID:  1,
			Matches:         []MatchRecord{},
			NextMatchID:     1,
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

	// Ensure maps are initialized
	if s.data.Users == nil {
		s.data.Users = make(map[string]*User)
	}
	if s.data.Sessions == nil {
		s.data.Sessions = make(map[string]*Session)
	}
	if s.data.PracticeHistory == nil {
		s.data.PracticeHistory = make(map[string]map[string]PracticeRecord)
	}

	for _, u := range s.data.Users {
		ensureUserMaps(u)
	}

	// Seed default accounts if missing
	changed := false
	if _, ok := s.data.Users["chienbinh"]; !ok {
		hashedUser, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
		s.data.Users["chienbinh"] = newUser("chienbinh", string(hashedUser), false)
		s.data.Users["chienbinh"].Score = 1080
		s.data.Users["chienbinh"].Wins = 3
		s.data.Users["chienbinh"].MatchesPlayed = 5
		changed = true
	}
	if _, ok := s.data.Users["admin"]; !ok {
		hashedAdmin, _ := bcrypt.GenerateFromPassword([]byte("admin@2026"), bcrypt.DefaultCost)
		s.data.Users["admin"] = newUser("admin", string(hashedAdmin), true)
		s.data.Users["admin"].Score = 1250
		changed = true
	}

	// Seed default 30-question Python bank if empty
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

	// Cleanup expired sessions on startup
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
		Username:         username,
		Password:         passwordHash,
		IsAdmin:          isAdmin,
		Score:            1000,
		CompletedLessons: make(map[int]bool),
		CompletedMaps:    make(map[int]int),
		SolvedChallenges: make(map[string]bool),
		CreatedAt:        now,
		LastLoginAt:      now,
	}
}

func ensureUserMaps(u *User) {
	if u.CompletedLessons == nil {
		u.CompletedLessons = make(map[int]bool)
	}
	if u.CompletedMaps == nil {
		u.CompletedMaps = make(map[int]int)
	}
	if u.SolvedChallenges == nil {
		u.SolvedChallenges = make(map[string]bool)
	}
	if u.Score == 0 {
		u.Score = 1000
	}
}

func cloneUser(u *User) User {
	cp := *u
	cp.CompletedLessons = make(map[int]bool, len(u.CompletedLessons))
	for k, v := range u.CompletedLessons {
		cp.CompletedLessons[k] = v
	}
	cp.CompletedMaps = make(map[int]int, len(u.CompletedMaps))
	for k, v := range u.CompletedMaps {
		cp.CompletedMaps[k] = v
	}
	cp.SolvedChallenges = make(map[string]bool, len(u.SolvedChallenges))
	for k, v := range u.SolvedChallenges {
		cp.SolvedChallenges[k] = v
	}
	return cp
}

// saveLocked writes DB atomically via temp file + rename.
func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}

func generateSecureToken(numBytes int) string {
	b := make([]byte, numBytes)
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
		return "Mật khẩu cần gồm chữ hoa, chữ thường, chữ số và ký tự đặc biệt."
	}
	return ""
}

func (s *Store) RegisterUser(username, password, confirmPassword string) error {
	username = strings.TrimSpace(username)
	if !usernameRegex.MatchString(username) {
		return errors.New("Tên tài khoản phải từ 3-24 ký tự, chỉ gồm chữ cái, số và dấu gạch dưới (_).")
	}
	if password != confirmPassword {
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
		return User{}, errors.New("Sai tên đăng nhập hoặc mật khẩu.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)); err != nil {
		return User{}, errors.New("Sai tên đăng nhập hoặc mật khẩu.")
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
		return errors.New("Mật khẩu hiện tại không chính xác.")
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
		if list[i].Wins != list[j].Wins {
			return list[i].Wins > list[j].Wins
		}
		return list[i].Username < list[j].Username
	})
	return list
}

// ==================== PROGRESS & MATCH HISTORY ====================

func (s *Store) CompleteLesson(username string, lessonID int) (int, bool) {
	if username == "" || lessonID < 1 || lessonID > 10 {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.data.Users[username]
	if !ok {
		return 0, false
	}
	ensureUserMaps(u)
	isNew := !u.CompletedLessons[lessonID]
	u.CompletedLessons[lessonID] = true
	if isNew {
		u.Score += 15
		u.TotalPoints += 150
	}
	_ = s.saveLocked()
	return u.Score, isNew
}

func (s *Store) CompleteMap(username string, mapID int, score int) (int, bool) {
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
	prevBest, existed := u.CompletedMaps[mapID]
	if !existed {
		u.Score += 25
		u.TotalPoints += 250
	}
	if score > prevBest {
		u.CompletedMaps[mapID] = score
	}
	_ = s.saveLocked()
	return u.Score, !existed
}

func (s *Store) SolveChallenge(username string, challengeID string) (int, bool) {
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
		u.TotalPoints += 200
	}
	_ = s.saveLocked()
	return u.Score, isNew
}

// RecordMultiplayerMatch updates Elo ratings for registered players and records match history.
func (s *Store) RecordMultiplayerMatch(roomCode, mode, topic string, totalRounds int, scores map[string]int) MatchRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	type entry struct {
		name  string
		score int
	}
	ranked := make([]entry, 0, len(scores))
	for name, sc := range scores {
		ranked = append(ranked, entry{name: name, score: sc})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].name < ranked[j].name
	})

	winner := ""
	if len(ranked) > 0 {
		winner = ranked[0].name
	}

	isRanked := len(ranked) >= 2
	results := make([]MatchPlayerResult, 0, len(ranked))

	for idx, e := range ranked {
		res := MatchPlayerResult{
			Username: e.name,
			Score:    e.score,
		}
		if u, ok := s.data.Users[e.name]; ok {
			ensureUserMaps(u)
			u.TotalPoints += e.score
			if isRanked {
				u.MatchesPlayed++
				// Standard rank-based Elo adjustment
				delta := 0
				if idx == 0 && e.score > 0 {
					u.Wins++
					delta = 25 + int(math.Min(15, float64(e.score)/500.0))
				} else if idx == len(ranked)-1 {
					u.Losses++
					delta = -15
				} else {
					delta = 5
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
		results = append(results, res)
	}

	rec := MatchRecord{
		ID:         s.data.NextMatchID,
		RoomCode:   roomCode,
		Mode:       mode,
		Topic:      topic,
		TotalRound: totalRounds,
		Winner:     winner,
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

// ==================== QUESTION BANK (CRUD) ====================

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
		return QuestionItem{}, errors.New("Câu hỏi cần có nội dung, ít nhất 2 đáp án và chỉ số đáp án đúng hợp lệ.")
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

// ==================== ADMIN USER MANAGEMENT ====================

func (s *Store) AdminResetUserScore(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.data.Users[username]
	if !ok {
		return errors.New("Không tìm thấy người dùng.")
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
		return errors.New("Không thể thay đổi quyền của tài khoản admin gốc.")
	}
	u, ok := s.data.Users[username]
	if !ok {
		return errors.New("Không tìm thấy người dùng.")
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
		return errors.New("Không tìm thấy người dùng.")
	}
	delete(s.data.Users, username)
	for tok, sess := range s.data.Sessions {
		if sess.Username == username {
			delete(s.data.Sessions, tok)
		}
	}
	return s.saveLocked()
}

// ==================== DEFAULT 30 PYTHON QUESTIONS ====================

func defaultQuestionBank() []QuestionItem {
	return []QuestionItem{
		// BASIC
		{ID: 1, Topic: "basic", Question: "Hàm type(10 / 2) trong Python trả về kiểu dữ liệu nào?", Code: "print(type(10 / 2))", Options: []string{"<class 'int'>", "<class 'float'>", "<class 'double'>", "<class 'number'>"}, Ans: 1, Exp: "Toán tử '/' trong Python 3 luôn trả về kiểu số thực float (10 / 2 = 5.0)."},
		{ID: 2, Topic: "basic", Question: "Kết quả của phép toán 2 ** 3 ** 2 trong Python là bao nhiêu?", Code: "print(2 ** 3 ** 2)", Options: []string{"64", "512", "36", "256"}, Ans: 1, Exp: "Toán tử lũy thừa '**' kết hợp từ phải sang trái: 3 ** 2 = 9, sau đó 2 ** 9 = 512."},
		{ID: 3, Topic: "basic", Question: "Giá trị nào sau đây được Python đánh giá là Falsy (tương đương False)?", Code: "# Kiểm tra bool(x)", Options: []string{"[] (List rỗng)", "[0]", "'False'", "1"}, Ans: 0, Exp: "Trong Python, tập hợp rỗng [], {}, (), chuỗi rỗng '', số 0 và None đều là Falsy."},
		{ID: 4, Topic: "basic", Question: "Kết quả của phép chia lấy phần nguyên -7 // 2 trong Python là gì?", Code: "print(-7 // 2)", Options: []string{"-3", "-4", "-3.5", "3"}, Ans: 1, Exp: "Toán tử '//' luôn làm tròn xuống (floor division), nên -3.5 làm tròn xuống thành -4."},
		{ID: 5, Topic: "basic", Question: "Biểu thức bool('0') trong Python cho kết quả nào?", Code: "print(bool('0'))", Options: []string{"False", "True", "0", "Lỗi TypeError"}, Ans: 1, Exp: "Chuỗi '0' khác rỗng (độ dài = 1) nên khi ép kiểu bool luôn trả về True."},
		{ID: 6, Topic: "basic", Question: "Tên biến nào sau đây HỢP LỆ trong Python?", Code: "# Quy tắc đặt tên định danh", Options: []string{"2fast", "user-name", "_py_2026", "lambda"}, Ans: 2, Exp: "Tên biến được bắt đầu bằng chữ cái hoặc '_', không bắt đầu bằng số và không trùng từ khóa."},

		// CONTROL FLOW
		{ID: 7, Topic: "control", Question: "Khối lệnh nào luôn luôn được thực thi dù có xảy ra ngoại lệ hay không?", Code: "try:\n    x = 1 / 0\nexcept ZeroDivisionError:\n    pass", Options: []string{"else", "finally", "catch", "defer"}, Ans: 1, Exp: "Khối lệnh 'finally:' luôn được thực thi cuối cùng trong cấu trúc try-except."},
		{ID: 8, Topic: "control", Question: "Đoạn mã dưới đây in ra bao nhiêu dòng?", Code: "for i in range(2, 10, 3):\n    print(i)", Options: []string{"2 dòng", "3 dòng", "4 dòng", "8 dòng"}, Ans: 1, Exp: "range(2, 10, 3) sinh ra 3 giá trị: 2, 5, 8 (vì 11 >= 10 nên dừng)."},
		{ID: 9, Topic: "control", Question: "Khi nào khối 'else' đi kèm vòng lặp 'for' được thực thi?", Code: "for x in nums:\n    if x == 0:\n        break\nelse:\n    print('OK')", Options: []string{"Khi vòng lặp gặp lệnh break", "Khi vòng lặp kết thúc bình thường không gặp break", "Luôn luôn chạy", "Không bao giờ hợp lệ"}, Ans: 1, Exp: "Trong Python, khối else của for/while chạy khi vòng lặp kết thúc tự nhiên mà không bị ngắt bởi break."},
		{ID: 10, Topic: "control", Question: "Từ khóa 'pass' trong Python có tác dụng gì?", Code: "def todo():\n    pass", Options: []string{"Thoát khỏi hàm", "Bỏ qua lần lặp", "Lệnh rỗng giữ chỗ cú pháp", "Bỏ qua ngoại lệ"}, Ans: 2, Exp: "'pass' là câu lệnh rỗng (no-op) dùng để giữ chỗ khi cú pháp yêu cầu có khối lệnh."},

		// DATA STRUCTURES
		{ID: 11, Topic: "data", Question: "Kết quả của cú pháp cắt lát (List Slicing) sau là gì?", Code: "arr = [10, 20, 30, 40, 50]\nprint(arr[1:4])", Options: []string{"[20, 30, 40]", "[10, 20, 30]", "[20, 30, 40, 50]", "[30, 40]"}, Ans: 0, Exp: "arr[1:4] lấy từ chỉ số 1 đến trước chỉ số 4, tức [20, 30, 40]."},
		{ID: 12, Topic: "data", Question: "Cấu trúc dữ liệu nào sau đây là Immutable (Bất biến) trong Python?", Code: "# Không thể thay đổi phần tử sau khi tạo", Options: []string{"List", "Tuple", "Dictionary", "Set"}, Ans: 1, Exp: "Tuple là kiểu dữ liệu bất biến (immutable), không thể chỉnh sửa phần tử sau khi khởi tạo."},
		{ID: 13, Topic: "data", Question: "Phương thức nào lấy giá trị theo Key an toàn không gây lỗi KeyError?", Code: "d = {'score': 100}", Options: []string{"d.fetch('score')", "d.find('score')", "d.get('score')", "d.search('score')"}, Ans: 2, Exp: "dict.get(key, default) trả về None (hoặc default) nếu không tìm thấy key thay vì báo KeyError."},
		{ID: 14, Topic: "data", Question: "Phương thức nào dùng để thêm một phần tử vào cuối List?", Code: "nums = [1, 2, 3]\nnums.____(4)", Options: []string{"push(4)", "add(4)", "append(4)", "insert(4)"}, Ans: 2, Exp: "list.append(x) chèn phần tử x vào cuối danh sách trong O(1) trung bình."},
		{ID: 15, Topic: "data", Question: "Kết quả in ra màn hình của đoạn mã dưới đây là gì?", Code: "s = {1, 2, 2, 3, 3, 3}\nprint(len(s))", Options: []string{"6", "3", "2", "Lỗi cú pháp"}, Ans: 1, Exp: "Set tự động loại bỏ phần tử trùng lặp, nên s còn {1, 2, 3} có độ dài bằng 3."},
		{ID: 16, Topic: "data", Question: "Kết quả của đoạn code đảo ngược chuỗi sau là gì?", Code: "s = 'Python'\nprint(s[::-1])", Options: []string{"'Python'", "'nohtyP'", "'Pto'", "Lỗi IndexError"}, Ans: 1, Exp: "Bước nhảy -1 trong slicing s[::-1] duyệt chuỗi từ cuối về đầu, trả về 'nohtyP'."},
		{ID: 17, Topic: "data", Question: "Kiểu dữ liệu của biến x trong câu lệnh x = {} là gì?", Code: "x = {}\nprint(type(x))", Options: []string{"<class 'set'>", "<class 'dict'>", "<class 'tuple'>", "<class 'list'>"}, Ans: 1, Exp: "Cặp ngoặc nhọn rỗng {} tạo ra Dictionary rỗng. Để tạo Set rỗng phải dùng set()."},
		{ID: 18, Topic: "data", Question: "Đoạn code dưới đây in ra kết quả gì?", Code: "a = [1, 2]\nb = a\nb.append(3)\nprint(len(a))", Options: []string{"2", "3", "Lỗi", "None"}, Ans: 1, Exp: "b = a chỉ sao chép tham chiếu đến cùng một List trong bộ nhớ, nên sửa b cũng làm thay đổi a."},

		// FUNCTIONS & OOP
		{ID: 19, Topic: "functions", Question: "Từ khóa nào dùng để khai báo một hàm vô danh (Anonymous Function)?", Code: "f = ____ x: x * 2\nprint(f(5))", Options: []string{"def", "func", "lambda", "arrow"}, Ans: 2, Exp: "Từ khóa 'lambda' dùng để tạo hàm vô danh ngắn gọn trên một dòng."},
		{ID: 20, Topic: "functions", Question: "Trong định nghĩa hàm def f(*args, **kwargs), kiểu dữ liệu của args và kwargs lần lượt là gì?", Code: "def f(*args, **kwargs):\n    return type(args), type(kwargs)", Options: []string{"list và dict", "tuple và dict", "tuple và set", "list và tuple"}, Ans: 1, Exp: "*args gom tham số vị trí thành tuple; **kwargs gom tham số từ khóa thành dict."},
		{ID: 21, Topic: "functions", Question: "Nếu một hàm Python không có câu lệnh return, nó trả về giá trị gì?", Code: "def say_hi():\n    print('Hi')\nprint(say_hi())", Options: []string{"0", "False", "None", "''"}, Ans: 2, Exp: "Mọi hàm trong Python không có lệnh return rõ ràng đều mặc định trả về None."},
		{ID: 22, Topic: "oop", Question: "Phương thức đặc biệt nào được gọi tự động khi khởi tạo một đối tượng từ Class?", Code: "class Hero:\n    def ____(self, name):\n        self.name = name", Options: []string{"__start__", "__init__", "__create__", "__constructor__"}, Ans: 1, Exp: "__init__ là phương thức khởi tạo thuộc tính cho đối tượng vừa được tạo ra."},
		{ID: 23, Topic: "oop", Question: "Hàm tích hợp nào kiểm tra một đối tượng có thuộc một Class (hoặc lớp con của nó) hay không?", Code: "isinstance(obj, MyClass)", Options: []string{"typeof()", "isinstance()", "isclass()", "inherits()"}, Ans: 1, Exp: "isinstance(obj, cls) trả về True nếu obj là thể hiện của cls hoặc lớp kế thừa từ cls."},
		{ID: 24, Topic: "oop", Question: "Phương thức dunder nào quyết định chuỗi hiển thị khi gọi print(obj)?", Code: "class Card:\n    def ____(self):\n        return 'Ace'", Options: []string{"__print__", "__text__", "__str__", "__show__"}, Ans: 2, Exp: "__str__ trả về biểu diễn chuỗi thân thiện với người dùng khi gọi str(obj) hoặc print(obj)."},

		// ADVANCED (Pythonic, Asyncio, Big-O, Testing)
		{ID: 25, Topic: "advanced", Question: "Kết quả của List Comprehension sau là gì?", Code: "res = [x * 2 for x in range(4) if x % 2 == 1]\nprint(res)", Options: []string{"[0, 2, 4, 6]", "[2, 6]", "[1, 3]", "[0, 4]"}, Ans: 1, Exp: "range(4) có các số lẻ là 1 và 3; nhân đôi thu được [2, 6]."},
		{ID: 26, Topic: "advanced", Question: "Từ khóa nào biến một hàm Python thành Generator sinh giá trị lười (lazy)?", Code: "def gen():\n    ____ 1\n    ____ 2", Options: []string{"return", "async", "yield", "emit"}, Ans: 2, Exp: "Từ khóa 'yield' tạm dừng hàm và trả từng phần tử khi gọi next(), giúp tiết kiệm RAM tối đa."},
		{ID: 27, Topic: "advanced", Question: "Độ phức tạp thời gian trung bình của phép kiểm tra 'x in my_set' là bao nhiêu?", Code: "my_set = {10, 20, 30, 40}\nprint(30 in my_set)", Options: []string{"O(1)", "O(log n)", "O(n)", "O(n²)"}, Ans: 0, Exp: "Set và Dictionary dùng bảng băm (Hash Table) nên tra cứu trung bình đạt O(1)."},
		{ID: 28, Topic: "advanced", Question: "Lệnh nào nên dùng để tạm chờ 1 giây mà KHÔNG làm nghẽn Event Loop trong hàm async?", Code: "async def task():\n    await ____", Options: []string{"time.sleep(1)", "asyncio.sleep(1)", "thread.wait(1)", "os.pause(1)"}, Ans: 1, Exp: "asyncio.sleep(1) là coroutine bất đồng bộ nhường quyền điều khiển cho Event Loop, còn time.sleep chặn cả luồng."},
		{ID: 29, Topic: "advanced", Question: "Chế độ mở file nào ghi nối tiếp nội dung mới vào cuối file mà không xóa dữ liệu cũ?", Code: "with open('log.txt', ____) as f:\n    f.write('new line\\n')", Options: []string{"'w'", "'r'", "'a'", "'x'"}, Ans: 2, Exp: "Chế độ 'a' (append) ghi thêm vào cuối file; chế độ 'w' sẽ ghi đè xóa sạch nội dung cũ."},
		{ID: 30, Topic: "advanced", Question: "Decorator @staticmethod trong Python Class có đặc điểm gì?", Code: "class Math:\n    @staticmethod\n    def add(a, b): return a + b", Options: []string{"Bắt buộc nhận tham số self", "Bắt buộc nhận tham số cls", "Không nhận tự động self hay cls", "Không thể gọi qua tên Class"}, Ans: 2, Exp: "@staticmethod là hàm tiện ích nằm trong namespace của Class, không nhận tham số ẩn self hay cls."},
	}
}
