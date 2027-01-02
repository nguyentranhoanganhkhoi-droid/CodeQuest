package main

import (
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

type CodeTestCase struct {
	Name  string `json:"name"`
	Check string `json:"check"`
}

type CodeProblem struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Difficulty  string         `json:"difficulty"` // "easy", "medium", "hard"
	Topic       string         `json:"topic"`
	Description string         `json:"description"`
	Examples    string         `json:"examples"`
	StarterCode string         `json:"starterCode"`
	Tests       []CodeTestCase `json:"tests"`
	Solution    string         `json:"solution"`
	Complexity  string         `json:"complexity"`
	Hint        string         `json:"hint"`
}

func DefaultCodeProblems() []CodeProblem {
	return []CodeProblem{
		{
			ID:          "even_sum",
			Title:       "Tổng Các Số Chẵn Từ 1 Đến N",
			Difficulty:  "easy",
			Topic:       "Vòng lặp & Điều kiện",
			Description: "Viết hàm <code>tong_so_chan(n)</code> trả về tổng tất cả các số nguyên dương chẵn nhỏ hơn hoặc bằng <code>n</code>. Nếu <code>n &lt; 2</code> trả về <code>0</code>.",
			Examples:    "tong_so_chan(10) -> 30 (2+4+6+8+10)\ntong_so_chan(5)  -> 6 (2+4)\ntong_so_chan(1)  -> 0",
			StarterCode: "def tong_so_chan(n):\n    # Viết code của bạn tại đây\n    return 0\n\nprint(tong_so_chan(10))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: n = 10 -> 30", Check: "assert tong_so_chan(10) == 30, f'Nhận được {tong_so_chan(10)}'"},
				{Name: "Test 2: n = 5 -> 6", Check: "assert tong_so_chan(5) == 6"},
				{Name: "Test 3: n = 1 -> 0", Check: "assert tong_so_chan(1) == 0"},
				{Name: "Test 4: n = 100 -> 2550", Check: "assert tong_so_chan(100) == 2550"},
			},
			Solution:   "def tong_so_chan(n):\n    if n < 2:\n        return 0\n    k = n // 2\n    return k * (k + 1)\n",
			Complexity: "O(1) bằng công thức cấp số cộng (hoặc O(n) nếu dùng vòng lặp)",
			Hint:       "Có thể dùng sum(range(2, n + 1, 2)) hoặc công thức toán k*(k+1) với k = n // 2.",
		},
		{
			ID:          "is_palindrome",
			Title:       "Kiểm Tra Chuỗi Đối Xứng (Palindrome)",
			Difficulty:  "easy",
			Topic:       "Xử lý Chuỗi",
			Description: "Viết hàm <code>la_chuoi_doi_xung(s)</code> kiểm tra chuỗi <code>s</code> có đọc xuôi ngược giống nhau hay không (không phân biệt chữ hoa/thường và bỏ qua khoảng trắng).",
			Examples:    `la_chuoi_doi_xung("Madam") -> True` + "\n" + `la_chuoi_doi_xung("nurses run") -> True` + "\n" + `la_chuoi_doi_xung("Python") -> False`,
			StarterCode: "def la_chuoi_doi_xung(s):\n    # Chuẩn hóa chữ thường và bỏ khoảng trắng\n    return False\n\nprint(la_chuoi_doi_xung('Madam'))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: 'Madam' -> True", Check: "assert la_chuoi_doi_xung('Madam') is True"},
				{Name: "Test 2: 'nurses run' -> True", Check: "assert la_chuoi_doi_xung('nurses run') is True"},
				{Name: "Test 3: 'Python' -> False", Check: "assert la_chuoi_doi_xung('Python') is False"},
				{Name: "Test 4: 'A man a plan a canal Panama' -> True", Check: "assert la_chuoi_doi_xung('A man a plan a canal Panama') is True"},
			},
			Solution:   "def la_chuoi_doi_xung(s):\n    clean = s.replace(' ', '').lower()\n    return clean == clean[::-1]\n",
			Complexity: "O(n) thời gian, O(n) bộ nhớ",
			Hint:       "Dùng .replace(' ', '').lower() rồi so sánh với chuỗi đảo ngược clean[::-1].",
		},
		{
			ID:          "second_largest",
			Title:       "Tìm Số Lớn Thứ Hai Duy Nhất",
			Difficulty:  "easy",
			Topic:       "List & Set",
			Description: "Viết hàm <code>so_lon_thu_hai(nums)</code> trả về giá trị lớn thứ hai (khác giá trị lớn nhất) trong danh sách <code>nums</code>. Nếu không tồn tại (ít hơn 2 giá trị khác nhau), trả về <code>None</code>.",
			Examples:    "so_lon_thu_hai([10, 20, 4, 20]) -> 10\nso_lon_thu_hai([5, 5, 5]) -> None",
			StarterCode: "def so_lon_thu_hai(nums):\n    # Viết code của bạn tại đây\n    return None\n\nprint(so_lon_thu_hai([10, 20, 4, 20]))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: [10, 20, 4, 20] -> 10", Check: "assert so_lon_thu_hai([10, 20, 4, 20]) == 10"},
				{Name: "Test 2: [-5, -1, -3] -> -3", Check: "assert so_lon_thu_hai([-5, -1, -3]) == -3"},
				{Name: "Test 3: [5, 5, 5] -> None", Check: "assert so_lon_thu_hai([5, 5, 5]) is None"},
				{Name: "Test 4: [7] -> None", Check: "assert so_lon_thu_hai([7]) is None"},
			},
			Solution:   "def so_lon_thu_hai(nums):\n    unique = sorted(set(nums))\n    if len(unique) < 2:\n        return None\n    return unique[-2]\n",
			Complexity: "O(n log n) khi dùng sorted(set), hoặc O(n) duyệt 1 vòng với 2 biến first/second",
			Hint:       "Loại bỏ phần tử trùng bằng set(nums) rồi sắp xếp hoặc duy trì 2 biến max1, max2.",
		},
		{
			ID:          "word_freq",
			Title:       "Đếm Tần Suất Từ Trong Văn Bản",
			Difficulty:  "medium",
			Topic:       "Dictionary & Chuỗi",
			Description: "Viết hàm <code>dem_tu(text)</code> chuyển toàn bộ chuỗi sang chữ thường, tách theo khoảng trắng và trả về Dictionary đếm số lần xuất hiện của mỗi từ.",
			Examples:    `dem_tu("Python go python AI") -> {'python': 2, 'go': 1, 'ai': 1}`,
			StarterCode: "def dem_tu(text):\n    freq = {}\n    # Tách từ và đếm tần suất\n    return freq\n\nprint(dem_tu('Python go python AI'))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: 'Python go python AI'", Check: `assert dem_tu('Python go python AI') == {'python': 2, 'go': 1, 'ai': 1}`},
				{Name: "Test 2: Chuỗi nhiều khoảng trắng", Check: `assert dem_tu('  a   b  A ') == {'a': 2, 'b': 1}`},
				{Name: "Test 3: Chuỗi rỗng -> {}", Check: `assert dem_tu('') == {}`},
			},
			Solution:   "def dem_tu(text):\n    freq = {}\n    for w in text.lower().split():\n        freq[w] = freq.get(w, 0) + 1\n    return freq\n",
			Complexity: "O(n) với n là tổng số ký tự của chuỗi",
			Hint:       "text.lower().split() tự động bỏ khoảng trắng thừa; dùng freq.get(w, 0) + 1 để cộng dồn.",
		},
		{
			ID:          "prime_filter",
			Title:       "Lọc Danh Sách Số Nguyên Tố",
			Difficulty:  "medium",
			Topic:       "Thuật toán Số học",
			Description: "Viết hàm <code>loc_so_nguyen_to(nums)</code> trả về List chứa các số nguyên tố có trong <code>nums</code> theo đúng thứ tự ban đầu.",
			Examples:    "loc_so_nguyen_to([1, 2, 3, 4, 5, 9, 11]) -> [2, 3, 5, 11]",
			StarterCode: "def loc_so_nguyen_to(nums):\n    # Viết hàm kiểm tra số nguyên tố và lọc danh sách\n    return []\n\nprint(loc_so_nguyen_to([1, 2, 3, 4, 5, 9, 11]))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: [1,2,3,4,5,9,11] -> [2,3,5,11]", Check: "assert loc_so_nguyen_to([1, 2, 3, 4, 5, 9, 11]) == [2, 3, 5, 11]"},
				{Name: "Test 2: Số âm và 0 -> []", Check: "assert loc_so_nguyen_to([-7, 0, 1, 4, 6]) == []"},
				{Name: "Test 3: [17, 19, 21, 23, 25] -> [17, 19, 23]", Check: "assert loc_so_nguyen_to([17, 19, 21, 23, 25]) == [17, 19, 23]"},
			},
			Solution:   "def loc_so_nguyen_to(nums):\n    def is_prime(x):\n        if x < 2:\n            return False\n        for d in range(2, int(x ** 0.5) + 1):\n            if x % d == 0:\n                return False\n        return True\n    return [x for x in nums if is_prime(x)]\n",
			Complexity: "O(n * sqrt(M)) với M là giá trị lớn nhất trong nums",
			Hint:       "Chỉ cần kiểm tra ước từ 2 đến int(x**0.5) + 1 thay vì duyệt đến x-1.",
		},
		{
			ID:          "two_sum",
			Title:       "Two Sum Tối Ưu O(n)",
			Difficulty:  "medium",
			Topic:       "Hash Map & Thuật toán",
			Description: "Cho danh sách số nguyên <code>nums</code> và tổng mục tiêu <code>target</code>. Viết hàm <code>two_sum(nums, target)</code> trả về <code>[i, j]</code> (<code>i &lt; j</code>) sao cho <code>nums[i] + nums[j] == target</code>.",
			Examples:    "two_sum([2, 7, 11, 15], 9) -> [0, 1]\ntwo_sum([3, 2, 4], 6) -> [1, 2]",
			StarterCode: "def two_sum(nums, target):\n    seen = {}\n    # Dùng Dictionary để tra cứu phần bù trong O(1)\n    return []\n\nprint(two_sum([2, 7, 11, 15], 9))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: [2,7,11,15], 9 -> [0,1]", Check: "assert two_sum([2, 7, 11, 15], 9) == [0, 1]"},
				{Name: "Test 2: [3,2,4], 6 -> [1,2]", Check: "assert two_sum([3, 2, 4], 6) == [1, 2]"},
				{Name: "Test 3: [3,3], 6 -> [0,1]", Check: "assert two_sum([3, 3], 6) == [0, 1]"},
				{Name: "Test 4: Mảng có số âm", Check: "assert two_sum([-3, 4, 3, 90], 0) == [0, 2]"},
			},
			Solution:   "def two_sum(nums, target):\n    seen = {}\n    for i, val in enumerate(nums):\n        need = target - val\n        if need in seen:\n            return [seen[need], i]\n        seen[val] = i\n    return []\n",
			Complexity: "O(n) thời gian, O(n) bộ nhớ",
			Hint:       "Lưu từng giá trị đã duyệt vào dict seen[val] = i; kiểm tra (target - val) in seen.",
		},
		{
			ID:          "flatten_unique",
			Title:       "Làm Phẳng Ma Trận & Giữ Phần Tử Duy Nhất",
			Difficulty:  "medium",
			Topic:       "List & Set",
			Description: "Viết hàm <code>lam_phang_duy_nhat(matrix)</code> nhận vào danh sách 2 chiều (List các List) và trả về List 1 chiều đã loại bỏ phần tử trùng lặp nhưng <strong>giữ đúng thứ tự xuất hiện đầu tiên</strong>.",
			Examples:    "lam_phang_duy_nhat([[1, 2], [2, 3], [1, 4]]) -> [1, 2, 3, 4]",
			StarterCode: "def lam_phang_duy_nhat(matrix):\n    seen = set()\n    result = []\n    # Duyệt từng hàng và phần tử\n    return result\n\nprint(lam_phang_duy_nhat([[1, 2], [2, 3], [1, 4]]))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: [[1,2],[2,3],[1,4]] -> [1,2,3,4]", Check: "assert lam_phang_duy_nhat([[1, 2], [2, 3], [1, 4]]) == [1, 2, 3, 4]"},
				{Name: "Test 2: Giữ thứ tự [3,1,2]", Check: "assert lam_phang_duy_nhat([[3, 1], [2, 3, 1]]) == [3, 1, 2]"},
				{Name: "Test 3: Ma trận rỗng -> []", Check: "assert lam_phang_duy_nhat([[], []]) == []"},
			},
			Solution:   "def lam_phang_duy_nhat(matrix):\n    seen = set()\n    result = []\n    for row in matrix:\n        for item in row:\n            if item not in seen:\n                seen.add(item)\n                result.append(item)\n    return result\n",
			Complexity: "O(N) với N là tổng số phần tử trong ma trận",
			Hint:       "Kết hợp một set `seen` để kiểm tra trùng O(1) và một list `result` để giữ nguyên thứ tự.",
		},
		{
			ID:          "binary_search",
			Title:       "Tìm Kiếm Nhị Phân O(log n)",
			Difficulty:  "hard",
			Topic:       "Tìm kiếm & Chia để trị",
			Description: "Cho danh sách số nguyên <code>arr</code> đã sắp xếp tăng dần và số <code>target</code>. Viết hàm <code>binary_search(arr, target)</code> trả về chỉ số của <code>target</code>, hoặc <code>-1</code> nếu không tìm thấy.",
			Examples:    "binary_search([1, 3, 5, 7, 9, 11], 7) -> 3\nbinary_search([1, 3, 5], 4) -> -1",
			StarterCode: "def binary_search(arr, target):\n    left, right = 0, len(arr) - 1\n    # Cài đặt vòng lặp while left <= right\n    return -1\n\nprint(binary_search([1, 3, 5, 7, 9, 11], 7))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: Tìm 7 -> index 3", Check: "assert binary_search([1, 3, 5, 7, 9, 11], 7) == 3"},
				{Name: "Test 2: Tìm phần tử đầu -> 0", Check: "assert binary_search([1, 3, 5, 7, 9], 1) == 0"},
				{Name: "Test 3: Tìm phần tử cuối -> 4", Check: "assert binary_search([1, 3, 5, 7, 9], 9) == 4"},
				{Name: "Test 4: Không tìm thấy -> -1", Check: "assert binary_search([1, 3, 5, 7, 9], 6) == -1"},
			},
			Solution:   "def binary_search(arr, target):\n    left, right = 0, len(arr) - 1\n    while left <= right:\n        mid = (left + right) // 2\n        if arr[mid] == target:\n            return mid\n        elif arr[mid] < target:\n            left = mid + 1\n        else:\n            right = mid - 1\n    return -1\n",
			Complexity: "O(log n) thời gian, O(1) bộ nhớ",
			Hint:       "Mỗi bước lấy mid = (left + right) // 2 và thu hẹp nửa trái hoặc nửa phải.",
		},
		{
			ID:          "valid_brackets",
			Title:       "Kiểm Tra Chuỗi Ngoặc Hợp Lệ (Stack)",
			Difficulty:  "hard",
			Topic:       "Ngăn xếp (Stack)",
			Description: "Viết hàm <code>ngoac_hop_le(s)</code> kiểm tra chuỗi chỉ gồm các ký tự <code>()[]{}</code> có đóng mở đúng cặp và đúng thứ tự hay không.",
			Examples:    `ngoac_hop_le("({[]})") -> True` + "\n" + `ngoac_hop_le("([)]") -> False`,
			StarterCode: "def ngoac_hop_le(s):\n    stack = []\n    pairs = {')': '(', ']': '[', '}': '{'}\n    # Duyệt từng ký tự trong s\n    return False\n\nprint(ngoac_hop_le('({[]})'))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: '({[]})' -> True", Check: "assert ngoac_hop_le('({[]})') is True"},
				{Name: "Test 2: '()[]{}' -> True", Check: "assert ngoac_hop_le('()[]{}') is True"},
				{Name: "Test 3: '([)]' -> False", Check: "assert ngoac_hop_le('([)]') is False"},
				{Name: "Test 4: '(((' -> False", Check: "assert ngoac_hop_le('(((') is False"},
				{Name: "Test 5: ']' -> False", Check: "assert ngoac_hop_le(']') is False"},
			},
			Solution:   "def ngoac_hop_le(s):\n    stack = []\n    pairs = {')': '(', ']': '[', '}': '{'}\n    for ch in s:\n        if ch in pairs:\n            if not stack or stack[-1] != pairs[ch]:\n                return False\n            stack.pop()\n        else:\n            stack.append(ch)\n    return len(stack) == 0\n",
			Complexity: "O(n) thời gian, O(n) bộ nhớ",
			Hint:       "Đẩy ngoặc mở vào stack; gặp ngoặc đóng thì kiểm tra đỉnh stack có khớp ngoặc mở tương ứng không.",
		},
		{
			ID:          "merge_intervals",
			Title:       "Gộp Các Khoảng Chồng Lấn (Merge Intervals)",
			Difficulty:  "hard",
			Topic:       "Sắp xếp & Tham lam",
			Description: "Cho danh sách các khoảng <code>[[start, end], ...]</code>. Viết hàm <code>gop_khoang(intervals)</code> gộp tất cả các khoảng giao nhau hoặc chạm nhau và trả về danh sách tăng dần.",
			Examples:    "gop_khoang([[1,3],[2,6],[8,10],[15,18]]) -> [[1,6],[8,10],[15,18]]",
			StarterCode: "def gop_khoang(intervals):\n    if not intervals:\n        return []\n    # Sắp xếp theo điểm bắt đầu rồi gộp dần\n    return []\n\nprint(gop_khoang([[1,3],[2,6],[8,10]]))\n",
			Tests: []CodeTestCase{
				{Name: "Test 1: [[1,3],[2,6],[8,10],[15,18]]", Check: "assert gop_khoang([[1, 3], [2, 6], [8, 10], [15, 18]]) == [[1, 6], [8, 10], [15, 18]]"},
				{Name: "Test 2: Chạm nhau [[1,4],[4,5]] -> [[1,5]]", Check: "assert gop_khoang([[1, 4], [4, 5]]) == [[1, 5]]"},
				{Name: "Test 3: Chưa sắp xếp [[5,7],[1,3],[2,6]] -> [[1,7]]", Check: "assert gop_khoang([[5, 7], [1, 3], [2, 6]]) == [[1, 7]]"},
			},
			Solution:   "def gop_khoang(intervals):\n    if not intervals:\n        return []\n    intervals.sort(key=lambda x: x[0])\n    merged = [intervals[0][:]]\n    for start, end in intervals[1:]:\n        if start <= merged[-1][1]:\n            merged[-1][1] = max(merged[-1][1], end)\n        else:\n            merged.append([start, end])\n    return merged\n",
			Complexity: "O(n log n) do bước sắp xếp ban đầu",
			Hint:       "Sắp xếp theo start; nếu khoảng mới có start <= end của khoảng cuối cùng trong merged thì cập nhật end = max(...).",
		},
	}
}

// ==================== 1v1 15-MINUTE CODE DUEL HUB ====================

const CodeDuelDurationSec = 15 * 60 // 15 phút = 900 giây

type CodeDuelPlayer struct {
	Hub         *CodeDuelHub
	Conn        *websocket.Conn
	Send        chan []byte
	Username    string
	Room        *CodeDuelRoom
	Code        string
	PassedTests int
	TotalTests  int
	Solved      bool
	ElapsedSec  int
	Submissions int
	Finished    bool
}

type CodeDuelRoom struct {
	Code        string
	Difficulty  string
	IsPublic    bool
	Host        string
	Problem     CodeProblem
	Players     map[*CodeDuelPlayer]bool
	Started     bool
	Ended       bool
	StartTime   time.Time
	DurationSec int
	StopTimer   chan struct{}
}

type CodeDuelPublicRoom struct {
	Code        string `json:"code"`
	Host        string `json:"host"`
	Difficulty  string `json:"difficulty"`
	PlayerCount int    `json:"playerCount"`
	Started     bool   `json:"started"`
}

type CodeDuelHub struct {
	mu      sync.Mutex
	players map[*CodeDuelPlayer]bool
	rooms   map[string]*CodeDuelRoom
	queue   []*CodeDuelPlayer
}

var GlobalCodeDuelHub = &CodeDuelHub{
	players: make(map[*CodeDuelPlayer]bool),
	rooms:   make(map[string]*CodeDuelRoom),
	queue:   []*CodeDuelPlayer{},
}

func pickCodeProblem(difficulty string) CodeProblem {
	all := DefaultCodeProblems()
	difficulty = strings.ToLower(strings.TrimSpace(difficulty))
	filtered := []CodeProblem{}
	for _, p := range all {
		if difficulty == "" || difficulty == "any" || p.Difficulty == difficulty {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) == 0 {
		filtered = all
	}
	rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	return filtered[rng.Intn(len(filtered))]
}

func (p *CodeDuelPlayer) sendJSON(action string, data interface{}) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action": action,
		"data":   data,
	})
	select {
	case p.Send <- payload:
	default:
	}
}

func (h *CodeDuelHub) broadcastRoomLocked(room *CodeDuelRoom, action string, data interface{}) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action": action,
		"data":   data,
	})
	for pl := range room.Players {
		select {
		case pl.Send <- payload:
		default:
		}
	}
}

func (h *CodeDuelHub) buildRoomStateLocked(room *CodeDuelRoom) map[string]interface{} {
	type playerState struct {
		Username    string `json:"username"`
		PassedTests int    `json:"passedTests"`
		TotalTests  int    `json:"totalTests"`
		Solved      bool   `json:"solved"`
		ElapsedSec  int    `json:"elapsedSec"`
		Submissions int    `json:"submissions"`
		IsHost      bool   `json:"isHost"`
	}
	plist := make([]playerState, 0, len(room.Players))
	for pl := range room.Players {
		plist = append(plist, playerState{
			Username:    pl.Username,
			PassedTests: pl.PassedTests,
			TotalTests:  pl.TotalTests,
			Solved:      pl.Solved,
			ElapsedSec:  pl.ElapsedSec,
			Submissions: pl.Submissions,
			IsHost:      pl.Username == room.Host,
		})
	}
	sort.Slice(plist, func(i, j int) bool {
		if plist[i].PassedTests != plist[j].PassedTests {
			return plist[i].PassedTests > plist[j].PassedTests
		}
		return plist[i].Username < plist[j].Username
	})

	remaining := room.DurationSec
	if room.Started && !room.Ended {
		elapsed := int(time.Since(room.StartTime).Seconds())
		remaining = room.DurationSec - elapsed
		if remaining < 0 {
			remaining = 0
		}
	}

	return map[string]interface{}{
		"roomCode":     room.Code,
		"difficulty":   room.Difficulty,
		"host":         room.Host,
		"started":      room.Started,
		"ended":        room.Ended,
		"durationSec":  room.DurationSec,
		"remainingSec": remaining,
		"players":      plist,
	}
}

func (h *CodeDuelHub) ListPublicRooms() []CodeDuelPublicRoom {
	h.mu.Lock()
	defer h.mu.Unlock()

	list := []CodeDuelPublicRoom{}
	for _, r := range h.rooms {
		if r.Ended || !r.IsPublic {
			continue
		}
		list = append(list, CodeDuelPublicRoom{
			Code:        r.Code,
			Host:        r.Host,
			Difficulty:  r.Difficulty,
			PlayerCount: len(r.Players),
			Started:     r.Started,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Code < list[j].Code })
	return list
}

func (h *CodeDuelHub) startMatchLocked(room *CodeDuelRoom) {
	if room.Started || room.Ended {
		return
	}
	room.Started = true
	room.StartTime = time.Now()
	room.DurationSec = CodeDuelDurationSec
	room.StopTimer = make(chan struct{})

	for pl := range room.Players {
		pl.Code = room.Problem.StarterCode
		pl.PassedTests = 0
		pl.TotalTests = len(room.Problem.Tests)
		pl.Solved = false
		pl.ElapsedSec = 0
		pl.Submissions = 0
		pl.Finished = false
	}

	// Send problem WITHOUT reference solution until match finishes!
	h.broadcastRoomLocked(room, "match_started", map[string]interface{}{
		"roomCode":    room.Code,
		"durationSec": room.DurationSec,
		"problem": map[string]interface{}{
			"id":          room.Problem.ID,
			"title":       room.Problem.Title,
			"difficulty":  room.Problem.Difficulty,
			"topic":       room.Problem.Topic,
			"description": room.Problem.Description,
			"examples":    room.Problem.Examples,
			"starterCode": room.Problem.StarterCode,
			"tests":       room.Problem.Tests,
			"hint":        room.Problem.Hint,
		},
	})
	h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))

	log.Printf("💻 [CodeDuel %s] Bắt đầu trận 1v1 15 phút — Bài: %s (%d đấu thủ)\n", room.Code, room.Problem.Title, len(room.Players))

	go h.runMatchTimer(room)
}

func (h *CodeDuelHub) runMatchTimer(room *CodeDuelRoom) {
	ticker := time.NewTicker(5 * time.Second)
	deadline := time.NewTimer(time.Duration(room.DurationSec) * time.Second)
	defer ticker.Stop()
	defer deadline.Stop()

	for {
		select {
		case <-room.StopTimer:
			return
		case <-ticker.C:
			h.mu.Lock()
			if room.Ended {
				h.mu.Unlock()
				return
			}
			h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
			h.mu.Unlock()
		case <-deadline.C:
			h.finishMatch(room, "⏰ Hết thời gian 15 phút thi đấu!")
			return
		}
	}
}

func (h *CodeDuelHub) finishMatch(room *CodeDuelRoom, reason string) {
	h.mu.Lock()
	if room.Ended {
		h.mu.Unlock()
		return
	}
	room.Ended = true
	if room.StopTimer != nil {
		select {
		case <-room.StopTimer:
		default:
			close(room.StopTimer)
		}
	}

	records := make([]CodeDuelPlayerRecord, 0, len(room.Players))
	for pl := range room.Players {
		records = append(records, CodeDuelPlayerRecord{
			Username:    pl.Username,
			PassedTests: pl.PassedTests,
			TotalTests:  len(room.Problem.Tests),
			ElapsedSec:  pl.ElapsedSec,
			Solved:      pl.Solved,
			Code:        pl.Code,
		})
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].Solved != records[j].Solved {
			return records[i].Solved
		}
		if records[i].PassedTests != records[j].PassedTests {
			return records[i].PassedTests > records[j].PassedTests
		}
		if records[i].ElapsedSec != records[j].ElapsedSec {
			if records[i].ElapsedSec == 0 {
				return false
			}
			if records[j].ElapsedSec == 0 {
				return true
			}
			return records[i].ElapsedSec < records[j].ElapsedSec
		}
		return records[i].Username < records[j].Username
	})

	winner := "DRAW"
	if len(records) == 1 {
		if records[0].Solved {
			winner = records[0].Username
		}
	} else if len(records) >= 2 {
		a, b := records[0], records[1]
		if a.PassedTests > b.PassedTests || (a.PassedTests == b.PassedTests && a.PassedTests > 0 && a.ElapsedSec < b.ElapsedSec) {
			winner = a.Username
		}
	}

	code := room.Code
	prob := room.Problem
	h.mu.Unlock()

	savedRec := GlobalStore.RecordCodeDuelMatch(code, prob.ID, prob.Title, winner, records)

	h.mu.Lock()
	h.broadcastRoomLocked(room, "match_finished", map[string]interface{}{
		"reason":   reason,
		"winner":   winner,
		"players":  savedRec.Players,
		"solution": prob.Solution,
		"problem": map[string]interface{}{
			"id":         prob.ID,
			"title":      prob.Title,
			"complexity": prob.Complexity,
			"hint":       prob.Hint,
			"solution":   prob.Solution,
		},
	})
	delete(h.rooms, room.Code)
	for pl := range room.Players {
		pl.Room = nil
	}
	h.mu.Unlock()
}

func (h *CodeDuelHub) removeFromQueueLocked(p *CodeDuelPlayer) {
	out := make([]*CodeDuelPlayer, 0, len(h.queue))
	for _, q := range h.queue {
		if q != p {
			out = append(out, q)
		}
	}
	h.queue = out
}

func (p *CodeDuelPlayer) readLoop() {
	defer func() {
		h := p.Hub
		h.mu.Lock()
		delete(h.players, p)
		h.removeFromQueueLocked(p)
		room := p.Room
		if room != nil {
			delete(room.Players, p)
			p.Room = nil
			if len(room.Players) == 0 {
				room.Ended = true
				if room.StopTimer != nil {
					select {
					case <-room.StopTimer:
					default:
						close(room.StopTimer)
					}
				}
				delete(h.rooms, room.Code)
			} else {
				if room.Host == p.Username {
					for rem := range room.Players {
						room.Host = rem.Username
						break
					}
				}
				h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
			}
		}
		h.mu.Unlock()
		_ = p.Conn.Close()
	}()

	for {
		_, raw, err := p.Conn.ReadMessage()
		if err != nil {
			break
		}
		var req struct {
			Action      string `json:"action"`
			RoomCode    string `json:"roomCode"`
			Difficulty  string `json:"difficulty"`
			IsPublic    bool   `json:"isPublic"`
			Code        string `json:"code"`
			PassedTests int    `json:"passedTests"`
			TotalTests  int    `json:"totalTests"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			continue
		}

		h := p.Hub
		switch req.Action {
		case "create_room":
			h.mu.Lock()
			h.removeFromQueueLocked(p)
			if p.Room == nil {
				code := generateInviteCode()
				for h.rooms[code] != nil {
					code = generateInviteCode()
				}
				prob := pickCodeProblem(req.Difficulty)
				room := &CodeDuelRoom{
					Code:        code,
					Difficulty:  prob.Difficulty,
					IsPublic:    req.IsPublic,
					Host:        p.Username,
					Problem:     prob,
					Players:     map[*CodeDuelPlayer]bool{p: true},
					DurationSec: CodeDuelDurationSec,
				}
				p.Room = room
				p.Code = prob.StarterCode
				h.rooms[code] = room
				h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
			}
			h.mu.Unlock()

		case "join_room":
			code := strings.ToUpper(strings.TrimSpace(req.RoomCode))
			h.mu.Lock()
			h.removeFromQueueLocked(p)
			room, ok := h.rooms[code]
			if !ok || room.Ended {
				h.mu.Unlock()
				p.sendJSON("room_error", map[string]string{"msg": "Không tìm thấy phòng code " + code + " hoặc phòng đã kết thúc."})
				continue
			}
			if len(room.Players) >= 2 && !room.Players[p] {
				h.mu.Unlock()
				p.sendJSON("room_error", map[string]string{"msg": "Phòng " + code + " đã đủ 2 đấu thủ 1v1."})
				continue
			}
			if p.Room == nil {
				p.Room = room
				p.Code = room.Problem.StarterCode
				room.Players[p] = true
				h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
				if len(room.Players) == 2 && !room.Started {
					h.startMatchLocked(room)
				}
			}
			h.mu.Unlock()

		case "quick_match":
			h.mu.Lock()
			if p.Room == nil {
				h.removeFromQueueLocked(p)
				if len(h.queue) >= 1 {
					opp := h.queue[0]
					h.queue = h.queue[1:]
					code := generateInviteCode()
					for h.rooms[code] != nil {
						code = generateInviteCode()
					}
					prob := pickCodeProblem(req.Difficulty)
					room := &CodeDuelRoom{
						Code:        code,
						Difficulty:  prob.Difficulty,
						IsPublic:    false,
						Host:        opp.Username,
						Problem:     prob,
						Players:     map[*CodeDuelPlayer]bool{opp: true, p: true},
						DurationSec: CodeDuelDurationSec,
					}
					opp.Room = room
					p.Room = room
					h.rooms[code] = room
					h.startMatchLocked(room)
				} else {
					h.queue = append(h.queue, p)
					p.sendJSON("queue_waiting", map[string]interface{}{"msg": "Đang tìm đối thủ Solo Code 1v1 (15 phút)..."})
				}
			}
			h.mu.Unlock()

		case "cancel_queue":
			h.mu.Lock()
			h.removeFromQueueLocked(p)
			h.mu.Unlock()
			p.sendJSON("queue_cancelled", map[string]bool{"ok": true})

		case "start_now":
			h.mu.Lock()
			room := p.Room
			if room != nil && !room.Started && !room.Ended && room.Host == p.Username {
				h.startMatchLocked(room)
			}
			h.mu.Unlock()

		case "code_sync":
			h.mu.Lock()
			if p.Room != nil && p.Room.Started && !p.Room.Ended {
				p.Code = req.Code
			}
			h.mu.Unlock()

		case "submit_code":
			h.mu.Lock()
			room := p.Room
			if room != nil && room.Started && !room.Ended {
				p.Code = req.Code
				p.Submissions++
				total := len(room.Problem.Tests)
				passed := req.PassedTests
				if passed < 0 {
					passed = 0
				}
				if passed > total {
					passed = total
				}
				p.TotalTests = total
				if passed > p.PassedTests || (passed == total && !p.Solved) {
					p.PassedTests = passed
					p.ElapsedSec = int(time.Since(room.StartTime).Seconds())
				}
				justSolved := false
				if passed == total && total > 0 {
					p.Solved = true
					p.Finished = true
					justSolved = true
				}
				h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
				if justSolved {
					h.broadcastRoomLocked(room, "player_solved", map[string]interface{}{
						"username":   p.Username,
						"elapsedSec": p.ElapsedSec,
					})
					h.mu.Unlock()
					// Brief 1.5s window so opponent's latest code snapshot arrives for post-match analysis
					go func(r *CodeDuelRoom, winnerName string) {
						time.Sleep(1500 * time.Millisecond)
						h.finishMatch(r, fmt.Sprintf("🏆 %s đã giải hoàn chỉnh 100%% test-case!", winnerName))
					}(room, p.Username)
					continue
				}
			}
			h.mu.Unlock()

		case "finish_early":
			h.mu.Lock()
			room := p.Room
			if room != nil && room.Started && !room.Ended {
				p.Code = req.Code
				p.Finished = true
				allDone := true
				for pl := range room.Players {
					if !pl.Finished {
						allDone = false
						break
					}
				}
				if allDone || len(room.Players) == 1 {
					h.mu.Unlock()
					h.finishMatch(room, "🏁 Trận đấu kết thúc — xem phân tích bài code!")
					continue
				}
				h.broadcastRoomLocked(room, "room_state", h.buildRoomStateLocked(room))
			}
			h.mu.Unlock()
		}
	}
}

func (p *CodeDuelPlayer) writeLoop() {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		_ = p.Conn.Close()
	}()
	for {
		select {
		case msg, ok := <-p.Send:
			if !ok {
				_ = p.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := p.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			if err := p.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func ServeCodeDuelWs(hub *CodeDuelHub, w http.ResponseWriter, r *http.Request, username string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Lỗi CodeDuel WS Upgrade:", err)
		return
	}
	pl := &CodeDuelPlayer{
		Hub:      hub,
		Conn:     conn,
		Send:     make(chan []byte, 256),
		Username: username,
	}
	hub.mu.Lock()
	hub.players[pl] = true
	hub.mu.Unlock()

	go pl.writeLoop()
	go pl.readLoop()
}
