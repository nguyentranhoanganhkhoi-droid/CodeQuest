// CodeQuest 4.0 Interactive Python Runner (Pyodide) + Deep Instant Line-by-Line & Flow Analyzer
(function (global) {
    let pyodideInstance = null;
    let pyodidePromise = null;

    function loadScript(src) {
        return new Promise((resolve, reject) => {
            if (document.querySelector(`script[src="${src}"]`)) {
                resolve();
                return;
            }
            const s = document.createElement('script');
            s.src = src;
            s.async = true;
            s.onload = resolve;
            s.onerror = () => reject(new Error('Không thể tải Pyodide CDN. Hãy kiểm tra kết nối mạng.'));
            document.head.appendChild(s);
        });
    }

    async function ensurePyodide(onStatus) {
        if (pyodideInstance) return pyodideInstance;
        if (!pyodidePromise) {
            pyodidePromise = (async () => {
                if (onStatus) onStatus('⏳ Đang tải Python 3.12 WebAssembly (chỉ mất vài giây lần đầu)...');
                await loadScript('https://cdn.jsdelivr.net/pyodide/v0.26.2/full/pyodide.js');
                if (onStatus) onStatus('🐍 Đang khởi tạo môi trường Python...');
                const py = await global.loadPyodide({
                    indexURL: 'https://cdn.jsdelivr.net/pyodide/v0.26.2/full/'
                });
                pyodideInstance = py;
                if (onStatus) onStatus('✅ Python 3.12 WebAssembly đã sẵn sàng!');
                return py;
            })().catch(err => {
                pyodidePromise = null;
                throw err;
            });
        }
        return pyodidePromise;
    }

    async function runPythonCode(code, onStatus) {
        const py = await ensurePyodide(onStatus);
        const start = performance.now();
        py.globals.set('_user_code', code);

        const runner = `
import io, sys, traceback, json
_stdout = io.StringIO()
_stderr = io.StringIO()
_old_out, _old_err = sys.stdout, sys.stderr
sys.stdout, sys.stderr = _stdout, _stderr
_ok = True
_err_msg = ""
_ns = {"__name__": "__main__"}
try:
    exec(_user_code, _ns)
except Exception:
    _ok = False
    _err_msg = traceback.format_exc()
finally:
    sys.stdout, sys.stderr = _old_out, _old_err

json.dumps({
    "ok": _ok,
    "stdout": _stdout.getvalue(),
    "stderr": _stderr.getvalue() + _err_msg
})
`;
        const raw = await py.runPythonAsync(runner);
        const result = JSON.parse(raw);
        result.ms = Math.round(performance.now() - start);
        return result;
    }

    async function gradePythonChallenge(code, testCases, onStatus) {
        const py = await ensurePyodide(onStatus);
        const start = performance.now();
        py.globals.set('_user_code', code);
        py.globals.set('_tests_json', JSON.stringify(testCases));

        const grader = `
import io, sys, traceback, json
_stdout = io.StringIO()
_old_out, _old_err = sys.stdout, sys.stderr
sys.stdout, sys.stderr = _stdout, _stdout
_ns = {"__name__": "__main__"}
_compile_err = ""
_results = []
try:
    exec(_user_code, _ns)
except Exception:
    _compile_err = traceback.format_exc()

if not _compile_err:
    _tests = json.loads(_tests_json)
    for t in _tests:
        try:
            exec(t["check"], _ns)
            _results.append({"name": t["name"], "passed": True, "error": ""})
        except AssertionError as ae:
            msg = str(ae) if str(ae) else "Kết quả không khớp giá trị mong đợi"
            _results.append({"name": t["name"], "passed": False, "error": msg})
        except Exception as ex:
            _results.append({"name": t["name"], "passed": False, "error": f"{type(ex).__name__}: {ex}"})

sys.stdout, sys.stderr = _old_out, _old_err

json.dumps({
    "compileError": _compile_err,
    "stdout": _stdout.getvalue(),
    "results": _results,
    "passedCount": sum(1 for r in _results if r["passed"]),
    "totalCount": len(_results),
    "allPassed": (not _compile_err) and len(_results) > 0 and all(r["passed"] for r in _results)
})
`;
        const raw = await py.runPythonAsync(grader);
        const res = JSON.parse(raw);
        res.ms = Math.round(performance.now() - start);
        return res;
    }

    // ==================== DEEP INSTANT PYTHON LINE-BY-LINE & ALGORITHM ANALYZER ====================

    function stripInlineComment(line) {
        let inSingle = false, inDouble = false;
        for (let i = 0; i < line.length; i++) {
            const ch = line[i];
            if (ch === "'" && !inDouble && line[i - 1] !== '\\') inSingle = !inSingle;
            else if (ch === '"' && !inSingle && line[i - 1] !== '\\') inDouble = !inDouble;
            else if (ch === '#' && !inSingle && !inDouble) {
                return { code: line.slice(0, i).trim(), comment: line.slice(i + 1).trim() };
            }
        }
        return { code: line.trim(), comment: '' };
    }

    function explainExpressionsInside(code) {
        const parts = [];
        if (/\.sort\s*\(/.test(code)) {
            if (/lambda/.test(code)) parts.push('`list.sort(key=lambda ...)` sắp xếp trực tiếp danh sách theo tiêu chí tự định nghĩa bằng hàm ẩn danh `lambda`');
            else parts.push('`list.sort()` sắp xếp trực tiếp các phần tử trong danh sách tăng dần (O(n log n))');
        }
        if (/\bsorted\s*\(/.test(code)) parts.push('`sorted(...)` tạo ra một danh sách mới đã được sắp xếp mà không sửa danh sách gốc');
        if (/\bset\s*\(/.test(code)) parts.push('`set(...)` chuyển dữ liệu sang tập hợp để loại bỏ phần tử trùng lặp và tra cứu nhanh O(1)');
        if (/\.get\s*\(/.test(code)) parts.push('`dict.get(key, default)` tra cứu khóa trong Dictionary an toàn, trả về giá trị mặc định nếu chưa có khóa');
        if (/\benumerate\s*\(/.test(code)) parts.push('`enumerate(...)` duyệt đồng thời cả chỉ số (index) lẫn giá trị phần tử');
        if (/\brange\s*\(/.test(code)) parts.push('`range(...)` sinh dãy số nguyên tuần tự để điều khiển số lần lặp');
        if (/\.append\s*\(/.test(code)) parts.push('`.append(...)` thêm một phần tử mới vào cuối danh sách trong O(1)');
        if (/\.pop\s*\(/.test(code)) parts.push('`.pop()` lấy ra và xóa phần tử ở đỉnh/cuối danh sách (cơ chế Stack LIFO)');
        if (/\.add\s*\(/.test(code)) parts.push('`.add(...)` đưa phần tử vào tập hợp `set` (tự tránh trùng)');
        if (/\.lower\s*\(/.test(code)) parts.push('`.lower()` chuẩn hóa toàn bộ chữ cái sang chữ thường');
        if (/\.replace\s*\(/.test(code)) parts.push('`.replace(a, b)` thay thế chuỗi con `a` thành `b` (thường dùng xóa khoảng trắng/ký tự thừa)');
        if (/\.split\s*\(/.test(code)) parts.push('`.split()` tách chuỗi thành danh sách các từ theo khoảng trắng/ký tự phân cách');
        if (/\blen\s*\(/.test(code)) parts.push('`len(...)` lấy số lượng phần tử / độ dài của cấu trúc dữ liệu');
        if (/\bmax\s*\(/.test(code)) parts.push('`max(...)` chọn giá trị lớn hơn');
        if (/\bmin\s*\(/.test(code)) parts.push('`min(...)` chọn giá trị nhỏ hơn');
        if (/\bsum\s*\(/.test(code)) parts.push('`sum(...)` tính tổng các phần tử số');
        if (/\[\s*::\s*-1\s*\]/.test(code)) parts.push('`[::-1]` cắt lát bước nhảy -1 để đảo ngược chuỗi hoặc danh sách');
        if (/\[\s*:\s*\]/.test(code)) parts.push('`[:]` tạo bản sao (copy) độc lập để tránh sửa nhầm dữ liệu gốc');
        if (/\[\s*1\s*:\s*\]/.test(code)) parts.push('`[1:]` cắt danh sách từ phần tử thứ 2 (chỉ số 1) đến hết');
        if (/\[\s*-1\s*\]/.test(code)) parts.push('`[-1]` truy cập nhanh phần tử cuối cùng trong danh sách');
        if (/\/\/\s*2/.test(code)) parts.push('`// 2` chia lấy phần nguyên cho 2 (dùng để lấy vị trí giữa `mid` hoặc đếm số chẵn)');
        if (/\*\*\s*0\.5/.test(code)) parts.push('`** 0.5` tính căn bậc hai để giảm số lần kiểm tra ước nguyên tố xuống √n');
        if (/\[.+\bfor\b.+\bin\b.+\]/.test(code)) parts.push('List Comprehension `[... for ... in ...]` tạo danh sách mới ngắn gọn chỉ trên 1 dòng');
        return parts;
    }

    function analyzePythonCodeInstant(src, problemMeta) {
        const rawLines = String(src || '').replace(/\r\n/g, '\n').split('\n');
        const summary = {
            valid: true,
            totalLines: rawLines.length,
            codeLines: 0,
            commentLines: 0,
            functions: [],
            maxLoopDepth: 0,
            estimatedBigO: 'O(1)',
            problemTitle: (problemMeta && problemMeta.title) ? problemMeta.title : '',
            problemComplexity: (problemMeta && problemMeta.complexity) ? problemMeta.complexity : '',
            overviewText: '',
            flowSteps: [],
            strengths: [],
            tips: [],
            lines: []
        };

        // Track indentation blocks to know exact enclosing context (func / loop / if)
        const blockStack = []; // [{ indent, kind, label }]
        let hasSort = false, hasComp = false, hasSetDict = false, hasPrint = false, hasRangeLen = false, hasEdgeCheck = false, hasBinaryDiv = false;
        let currentFunc = null;
        const flowSet = new Set();

        function pushFlow(key, stepTitle, stepDetail) {
            if (!flowSet.has(key)) {
                flowSet.add(key);
                summary.flowSteps.push({ title: stepTitle, detail: stepDetail });
            }
        }

        for (let i = 0; i < rawLines.length; i++) {
            const raw = rawLines[i];
            const lineNo = i + 1;
            const indent = raw.match(/^(\s*)/)[1].replace(/\t/g, '    ').length;
            const trimmed = raw.trim();

            if (!trimmed) continue;

            if (trimmed.startsWith('#')) {
                summary.commentLines++;
                summary.lines.push({
                    no: lineNo, indent, code: raw, tag: 'Ghi chú', kind: 'comment',
                    whatLineDoes: `Dòng ghi chú giải thích ý định lập trình: "${trimmed.slice(1).trim()}".`,
                    exprNotes: [],
                    roleInWhole: 'Giúp người đọc hiểu ý tưởng thuật toán (Python bỏ qua khi thực thi).'
                });
                continue;
            }

            summary.codeLines++;
            while (blockStack.length > 0 && indent <= blockStack[blockStack.length - 1].indent) {
                blockStack.pop();
            }
            const loopDepthNow = blockStack.filter(b => b.kind === 'loop').length;
            const inFunc = blockStack.find(b => b.kind === 'func');
            const parentBlock = blockStack.length > 0 ? blockStack[blockStack.length - 1] : null;

            const { code, comment } = stripInlineComment(trimmed);
            const exprNotes = explainExpressionsInside(code);

            if (/\.sort\s*\(|\bsorted\s*\(/.test(code)) hasSort = true;
            if (/\[.+\bfor\b.+\bin\b.+\]/.test(code)) hasComp = true;
            if (/\bset\s*\(|\{\s*\}|\{\s*['"]/.test(code)) hasSetDict = true;
            if (/\bprint\s*\(/.test(code)) hasPrint = true;
            if (/range\s*\(\s*len\s*\(/.test(code)) hasRangeLen = true;
            if (/\/\/\s*2/.test(code) && loopDepthNow > 0) hasBinaryDiv = true;

            let tag = 'Câu lệnh', kind = 'normal', whatLineDoes = '', roleInWhole = '';

            let m;
            if ((m = code.match(/^(async\s+)?def\s+([a-zA-Z_]\w*)\s*\(([^)]*)\)\s*(?:->\s*([^:]+))?\s*:/))) {
                const isAsync = !!m[1];
                const fnName = m[2];
                const params = m[3].trim();
                const retType = m[4] ? m[4].trim() : '';
                tag = isAsync ? 'Hàm Async' : 'Hàm';
                kind = 'func';
                currentFunc = { name: fnName, params, retType };
                summary.functions.push(currentFunc);
                whatLineDoes = `Khai báo ${isAsync ? 'hàm bất đồng bộ (coroutine) ' : 'hàm '} \`${fnName}\` nhận đầu vào (${params || 'không có tham số'})${retType ? `, khai báo kiểu trả về \`${retType}\`` : ''}.`;
                roleInWhole = `Đóng gói toàn bộ thuật toán giải bài vào hàm \`${fnName}\` để hệ thống chấm test gọi kiểm tra với nhiều bộ dữ liệu khác nhau.`;
                pushFlow('def_' + fnName, `Khởi tạo hàm \`${fnName}(${params})\``, `Nhận dữ liệu đầu vào (${params || 'rỗng'}) và tổ chức các bước xử lý bên trong.`);
                blockStack.push({ indent, kind: 'func', label: `hàm ${fnName}` });
            } else if ((m = code.match(/^class\s+([a-zA-Z_]\w*)(?:\(([^)]*)\))?\s*:/))) {
                tag = 'Lớp OOP';
                kind = 'func';
                whatLineDoes = `Định nghĩa lớp (Class) \`${m[1]}\`${m[2] ? ` kế thừa từ \`${m[2]}\`` : ''}.`;
                roleInWhole = `Tạo khuôn mẫu đối tượng chứa thuộc tính và phương thức xử lý dữ liệu.`;
                pushFlow('cls_' + m[1], `Định nghĩa lớp \`${m[1]}\``, `Gom trạng thái và hành vi vào một thực thể OOP.`);
                blockStack.push({ indent, kind: 'func', label: `class ${m[1]}` });
            } else if (/^(import|from)\s+/.test(code)) {
                tag = 'Import';
                kind = 'meta';
                whatLineDoes = `Nạp thư viện/module ngoài (\`${code}\`) để sử dụng các hàm có sẵn.`;
                roleInWhole = 'Cung cấp công cụ chuẩn (như `json`, `math`, `asyncio`...) phục vụ các dòng xử lý phía sau.';
            } else if ((m = code.match(/^for\s+(.+?)\s+in\s+(.+?)\s*:/))) {
                tag = 'Vòng lặp for';
                kind = 'loop';
                const newDepth = loopDepthNow + 1;
                if (newDepth > summary.maxLoopDepth) summary.maxLoopDepth = newDepth;
                whatLineDoes = `Vòng lặp \`for\` lần lượt lấy từng phần tử gán vào \`${m[1]}\` khi duyệt qua \`${m[2]}\`.`;
                roleInWhole = newDepth > 1
                    ? `Vòng lặp lồng cấp ${newDepth} (nằm trong ${parentBlock ? parentBlock.label : 'vòng ngoài'}) để duyệt chi tiết từng phần tử con.`
                    : `Duyệt qua tập dữ liệu đầu vào để áp dụng điều kiện/tính toán tích lũy ở các dòng bên trong.`;
                pushFlow('loop_' + newDepth, `Duyệt dữ liệu bằng vòng lặp \`for ${m[1]} in ${m[2]}\``, `Xử lý từng phần tử và cập nhật kết quả theo từng lượt lặp.`);
                blockStack.push({ indent, kind: 'loop', label: `vòng lặp for ${m[1]}` });
            } else if ((m = code.match(/^while\s+(.+?)\s*:/))) {
                tag = 'Vòng lặp while';
                kind = 'loop';
                const newDepth = loopDepthNow + 1;
                if (newDepth > summary.maxLoopDepth) summary.maxLoopDepth = newDepth;
                whatLineDoes = `Vòng lặp \`while\` tiếp tục lặp lại khối lệnh bên trong chừng nào điều kiện \`${m[1]}\` còn đúng (True).`;
                roleInWhole = `Thu hẹp dần phạm vi tìm kiếm / lặp đến khi đạt điều kiện dừng.`;
                pushFlow('while_' + newDepth, `Lặp điều kiện \`while ${m[1]}\``, `Tiếp tục cập nhật biến điều khiển cho tới khi tìm được đáp án hoặc hết miền tìm kiếm.`);
                blockStack.push({ indent, kind: 'loop', label: `vòng lặp while` });
            } else if ((m = code.match(/^if\s+(.+?)\s*:/))) {
                const cond = m[1];
                tag = 'Điều kiện if';
                kind = 'branch';
                const isGuard = (loopDepthNow === 0 && (/not\s+/.test(cond) || /<\s*[12]/.test(cond) || /==\s*0/.test(cond)));
                if (isGuard) hasEdgeCheck = true;
                whatLineDoes = `Kiểm tra điều kiện \`${cond}\`. Nếu đúng (True), chương trình chạy khối lệnh thụt lề ngay bên dưới.`;
                roleInWhole = isGuard
                    ? 'Kiểm tra trường hợp biên (Edge Case) ngay đầu hàm để trả kết quả an toàn, tránh lỗi truy cập rỗng.'
                    : (loopDepthNow > 0
                        ? 'Rẽ nhánh xử lý ngay trong từng lượt lặp: phân loại phần tử thỏa điều kiện để gộp, cộng dồn hoặc trả về ngay.'
                        : 'Phân nhánh logic tùy theo trạng thái dữ liệu.');
                if (isGuard) {
                    pushFlow('guard', `Kiểm tra điều kiện biên (\`if ${cond}\`)`, 'Xử lý sớm trường hợp đầu vào rỗng hoặc quá nhỏ trước khi chạy thuật toán chính.');
                } else {
                    pushFlow('branch', `Rẽ nhánh kiểm tra điều kiện (\`if ${cond}\`)`, 'Quyết định nhánh xử lý phù hợp cho dữ liệu hiện tại.');
                }
                blockStack.push({ indent, kind: 'branch', label: `nhánh if (${cond})` });
            } else if ((m = code.match(/^elif\s+(.+?)\s*:/))) {
                tag = 'Nhánh elif';
                kind = 'branch';
                whatLineDoes = `Nhánh kiểm tra phụ: nếu điều kiện \`if\` phía trên sai, kiểm tra tiếp \`${m[1]}\`.`;
                roleInWhole = 'Xử lý trường hợp trung gian tiếp theo trong chuỗi phân loại dữ liệu.';
                blockStack.push({ indent, kind: 'branch', label: `nhánh elif (${m[1]})` });
            } else if (/^else\s*:/.test(code)) {
                tag = 'Nhánh else';
                kind = 'branch';
                whatLineDoes = 'Nhánh dự phòng: chạy khi tất cả các điều kiện `if`/`elif` ngang cấp phía trên đều sai (False).';
                roleInWhole = 'Đảm bảo mọi trường hợp còn lại của dữ liệu đều được xử lý trọn vẹn.';
                blockStack.push({ indent, kind: 'branch', label: 'nhánh else' });
            } else if ((m = code.match(/^return(?:\s+(.*))?$/))) {
                tag = 'Trả về';
                kind = 'return';
                const val = (m[1] || 'None').trim();
                whatLineDoes = `Kết thúc ngay hàm hiện tại và trả giá trị \`${val}\` về cho nơi gọi hàm.`;
                roleInWhole = (parentBlock && parentBlock.kind === 'branch')
                    ? `Trả kết quả sớm ngay khi thỏa điều kiện ở ${parentBlock.label}.`
                    : `Trả ra đáp án cuối cùng sau khi các bước tính toán phía trên đã hoàn tất.`;
                if (!parentBlock || parentBlock.kind === 'func') {
                    pushFlow('return_final', `Trả về kết quả cuối cùng (\`return ${val}\`)`, 'Hoàn tất thuật toán và xuất đáp án để đối chiếu với các test-case.');
                }
            } else if (/^yield\b/.test(code)) {
                tag = 'Generator';
                kind = 'return';
                whatLineDoes = `Tạm dừng hàm generator và phát ra từng giá trị (\`${code}\`) mà không cần tạo cả mảng lớn trên RAM.`;
                roleInWhole = 'Sinh dữ liệu theo cơ chế lười (lazy evaluation), cực kỳ tiết kiệm bộ nhớ.';
            } else if (/^(break|continue|pass)\b/.test(code)) {
                tag = 'Điều khiển';
                kind = 'branch';
                whatLineDoes = code === 'break'
                    ? 'Thoát ngay lập tức khỏi vòng lặp đang chạy.'
                    : (code === 'continue' ? 'Bỏ qua các dòng còn lại của lượt lặp hiện tại và sang ngay lượt tiếp theo.' : 'Lệnh giữ chỗ `pass` — chưa có hành động thực thi.');
                roleInWhole = 'Điều hướng luồng chạy vòng lặp cho đúng logic bài toán.';
            } else if (/^try\s*:/.test(code)) {
                tag = 'Try/Except';
                kind = 'branch';
                whatLineDoes = 'Mở khối `try` để thử chạy đoạn code có thể phát sinh lỗi runtime.';
                roleInWhole = 'Bảo vệ chương trình khỏi bị crash khi gặp dữ liệu đặc biệt (như chia cho 0).';
                blockStack.push({ indent, kind: 'branch', label: 'khối try' });
            } else if (/^except\b/.test(code)) {
                tag = 'Bắt lỗi';
                kind = 'branch';
                whatLineDoes = `Bắt ngoại lệ (${code.replace(/:$/, '')}) nếu khối \`try\` gặp lỗi.`;
                roleInWhole = 'Chuyển hướng xử lý an toàn khi xảy ra lỗi thay vì dừng chương trình.';
                blockStack.push({ indent, kind: 'branch', label: 'khối except' });
            } else if ((m = code.match(/^([a-zA-Z_][\w\[\]\.,\s\-'"]*?)\s*(\+=|-=|\*=|\/=|\/\/=|%=)\s*(.+)$/))) {
                tag = 'Cập nhật';
                kind = 'assign';
                whatLineDoes = `Cập nhật trực tiếp biến \`${m[1].trim()}\` bằng toán tử \`${m[2]}\` với giá trị \`${m[3].trim()}\`.`;
                roleInWhole = loopDepthNow > 0
                    ? 'Tích lũy/thay đổi kết quả dần sau mỗi bước lặp.'
                    : 'Điều chỉnh giá trị biến chuẩn bị cho bước tiếp theo.';
            } else if ((m = code.match(/^([a-zA-Z_][\w\[\]\.,\s\-'"]*?)\s*=(?!=)\s*(.+)$/))) {
                tag = 'Gán biến';
                kind = 'assign';
                const lhs = m[1].trim();
                const rhs = m[2].trim();
                whatLineDoes = `Tạo/cập nhật \`${lhs}\` nhận giá trị \`${rhs}\`.`;
                if (/\[\s*\]|\{\s*\}|set\s*\(\s*\)/.test(rhs)) {
                    roleInWhole = `Khởi tạo cấu trúc lưu trữ trung gian \`${lhs}\` để gom kết quả hoặc đánh dấu các phần tử đã duyệt.`;
                    pushFlow('init_' + lhs, `Khởi tạo biến lưu trữ \`${lhs} = ${rhs}\``, 'Chuẩn bị bộ nhớ trung gian chứa kết quả hoặc bảng tra cứu nhanh.');
                } else if (/\[.+\bfor\b.+\bin\b.+\]/.test(rhs)) {
                    hasComp = true;
                    if (loopDepthNow + 1 > summary.maxLoopDepth) summary.maxLoopDepth = loopDepthNow + 1;
                    roleInWhole = 'Vừa duyệt, vừa lọc/biến đổi dữ liệu gọn trong 1 dòng bằng List Comprehension.';
                } else {
                    roleInWhole = loopDepthNow > 0
                        ? `Tính toán/cập nhật biến \`${lhs}\` phục vụ phép so sánh hoặc kết quả trong vòng lặp.`
                        : `Lưu trữ giá trị trung gian \`${lhs}\` để dùng lại ở các dòng phía sau.`;
                }
            } else if (/^print\s*\(/.test(code)) {
                tag = 'In thử';
                kind = 'io';
                whatLineDoes = `Gọi hàm \`print\` in kết quả \`${code}\` ra Console để bạn tự quan sát khi chạy thử.`;
                roleInWhole = 'Dùng để kiểm tra nhanh đầu ra trong quá trình code (không ảnh hưởng giá trị `return` của hàm).';
            } else if (/^[a-zA-Z_][\w\.\[\]\-]*\s*\(/.test(code)) {
                tag = 'Gọi phương thức';
                kind = 'call';
                whatLineDoes = `Thực thi lệnh gọi \`${code}\` để biến đổi trực tiếp dữ liệu hiện có.`;
                if (/\.sort\s*\(/.test(code)) {
                    roleInWhole = 'Sắp xếp dữ liệu đầu vào trước giúp vòng lặp phía sau duyệt tuần tự cực nhanh và đơn giản.';
                    pushFlow('sort', `Sắp xếp dữ liệu (\`${code}\`)`, 'Đưa dữ liệu về thứ tự chuẩn để dễ so sánh các phần tử liền kề.');
                } else if (/\.append\s*\(/.test(code)) {
                    roleInWhole = 'Ghi nhận thêm một phần tử đạt yêu cầu vào danh sách kết quả.';
                } else if (/\.pop\s*\(/.test(code)) {
                    roleInWhole = 'Gỡ phần tử đỉnh khỏi Stack sau khi đã ghép cặp khớp thành công.';
                } else {
                    roleInWhole = 'Cập nhật trạng thái cấu trúc dữ liệu để nối tiếp sang bước kế tiếp.';
                }
            } else {
                whatLineDoes = `Thực thi biểu thức Python: \`${code}\`.`;
                roleInWhole = 'Tham gia vào bước tính toán hiện tại của chương trình.';
            }

            if (comment) {
                whatLineDoes += ` (Ghi chú kèm theo: "${comment}").`;
            }

            summary.lines.push({
                no: lineNo,
                indent,
                code: raw,
                tag,
                kind,
                whatLineDoes,
                exprNotes,
                roleInWhole
            });
        }

        // Estimate Big-O accurately
        const d = summary.maxLoopDepth;
        if (hasBinaryDiv && d === 1) {
            summary.estimatedBigO = 'O(log n)';
        } else if (d === 0) {
            summary.estimatedBigO = hasSort ? 'O(n log n)' : 'O(1)';
        } else if (d === 1) {
            summary.estimatedBigO = hasSort ? 'O(n log n)' : 'O(n)';
        } else if (d === 2) {
            summary.estimatedBigO = 'O(n²)';
        } else {
            summary.estimatedBigO = `O(n^${d})`;
        }

        // Build whole-function overview ("Hàm này làm gì + kết hợp thành 1 bài ra sao")
        if (summary.functions.length > 0) {
            const mainFn = summary.functions[0];
            const probHint = summary.problemTitle ? ` để giải bài **"${summary.problemTitle}"**` : '';
            summary.overviewText = `Bài code định nghĩa hàm \`${mainFn.name}(${mainFn.params || ''})\`${probHint}, gồm ${summary.codeLines} dòng lệnh thực thi và ước lượng độ phức tạp ${summary.estimatedBigO}. Các dòng lệnh phối hợp theo ${summary.flowSteps.length || 1} bước từ trên xuống dưới:`;
        } else {
            summary.overviewText = `Đoạn code gồm ${summary.codeLines} dòng thực thi trực tiếp (chưa đóng gói trong hàm \`def\`), độ phức tạp ước lượng ${summary.estimatedBigO}.`;
        }

        // Strengths & Optimization Tips
        if (hasEdgeCheck) summary.strengths.push('Có kiểm tra trường hợp biên (rỗng / nhỏ hơn ngưỡng) rất an toàn.');
        if (hasSort) summary.strengths.push('Biết sắp xếp dữ liệu trước giúp logic xử lý phía sau gọn và hiệu quả (O(n log n)).');
        if (hasSetDict) summary.strengths.push('Tận dụng Set / Dictionary để tra cứu O(1), tránh duyệt tuyến tính chậm.');
        if (hasComp) summary.strengths.push('Viết gọn bằng List Comprehension chuẩn phong cách Pythonic.');
        if (hasBinaryDiv) summary.strengths.push('Áp dụng chia đôi khoảng tìm kiếm đạt tốc độ tối ưu O(log n).');
        if (d <= 1 && !hasSort && summary.codeLines > 0) summary.strengths.push('Không dùng vòng lặp lồng nhau — chạy rất nhanh khi dữ liệu lớn.');

        if (d >= 2) summary.tips.push('Đang có vòng lặp lồng nhau (O(n²)+): thử cân nhắc dùng Dictionary/Set hoặc sắp xếp để giảm xuống O(n) / O(n log n).');
        if (hasRangeLen) summary.tips.push('Có thể đổi `for i in range(len(arr))` thành `for i, val in enumerate(arr)` cho gọn và Pythonic hơn.');
        if (hasPrint) summary.tips.push('Đang có lệnh `print()` chạy thử ở ngoài — khi nộp bài chính thức bạn có thể xóa cho code gọn hơn.');
        if (summary.problemComplexity) summary.tips.push(`Độ phức tạp mục tiêu của bài này: ${summary.problemComplexity}.`);
        if (summary.tips.length === 0) summary.tips.push('Cấu trúc code rõ ràng, mạch lạc! Hãy đọc đối chiếu từng bước với Lời giải mẫu để rút thêm mẹo viết ngắn gọn hơn.');

        return summary;
    }

    async function analyzePythonCode(code, onStatus, problemMeta) {
        // Instant deterministic analyzer — works in < 5ms even offline, zero nonlocal/AST crash!
        return analyzePythonCodeInstant(code, problemMeta);
    }

    function escHtml(s) {
        return String(s || '').replace(/[&<>"']/g, m => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[m]));
    }

    // ==================== CYBER PYTHON SYNTAX HIGHLIGHTER ====================
    const PY_KEYWORDS = new Set([
        'def', 'return', 'if', 'elif', 'else', 'for', 'in', 'while', 'break', 'continue',
        'pass', 'import', 'from', 'as', 'and', 'or', 'not', 'is', 'True', 'False', 'None',
        'lambda', 'try', 'except', 'finally', 'raise', 'class', 'yield', 'with', 'async',
        'await', 'global', 'nonlocal', 'assert', 'del'
    ]);
    const PY_BUILTINS = new Set([
        'print', 'range', 'len', 'set', 'dict', 'list', 'tuple', 'int', 'float', 'str',
        'bool', 'sum', 'min', 'max', 'sorted', 'reversed', 'enumerate', 'zip', 'abs',
        'map', 'filter', 'any', 'all', 'round', 'type', 'isinstance', 'chr', 'ord', 'input'
    ]);

    function highlightPythonLine(line) {
        const s = String(line || '');
        let out = '';
        let i = 0;
        let expectFuncName = false;
        while (i < s.length) {
            const ch = s[i];
            // Comment
            if (ch === '#') {
                out += `<span class="py-cmt">${escHtml(s.slice(i))}</span>`;
                break;
            }
            // String literal (single or double)
            if (ch === "'" || ch === '"') {
                const q = ch;
                let j = i + 1;
                while (j < s.length) {
                    if (s[j] === '\\') { j += 2; continue; }
                    if (s[j] === q) { j++; break; }
                    j++;
                }
                out += `<span class="py-str">${escHtml(s.slice(i, j))}</span>`;
                i = j;
                continue;
            }
            // Number
            if (/[0-9]/.test(ch) && (i === 0 || !/[a-zA-Z0-9_]/.test(s[i - 1]))) {
                let j = i + 1;
                while (j < s.length && /[0-9._]/.test(s[j])) j++;
                out += `<span class="py-num">${escHtml(s.slice(i, j))}</span>`;
                i = j;
                continue;
            }
            // Identifier / keyword / builtin
            if (/[a-zA-Z_]/.test(ch)) {
                let j = i + 1;
                while (j < s.length && /[a-zA-Z0-9_]/.test(s[j])) j++;
                const word = s.slice(i, j);
                if (expectFuncName) {
                    out += `<span class="py-fn">${escHtml(word)}</span>`;
                    expectFuncName = false;
                } else if (PY_KEYWORDS.has(word)) {
                    out += `<span class="py-kw">${escHtml(word)}</span>`;
                    if (word === 'def' || word === 'class') expectFuncName = true;
                } else if (PY_BUILTINS.has(word)) {
                    out += `<span class="py-bi">${escHtml(word)}</span>`;
                } else if (s[j] === '(') {
                    out += `<span class="py-fn">${escHtml(word)}</span>`;
                } else {
                    out += escHtml(word);
                }
                i = j;
                continue;
            }
            // Operators
            if ('+-*/%=<>!&|^~:'.indexOf(ch) !== -1) {
                out += `<span class="py-op">${escHtml(ch)}</span>`;
                i++;
                continue;
            }
            out += escHtml(ch);
            i++;
        }
        return out || '&nbsp;';
    }

    function highlightPythonCode(code) {
        return String(code || '').replace(/\r\n/g, '\n').split('\n').map(l => highlightPythonLine(l)).join('\n');
    }

    // ==================== CYBER PARTICLE ENGINE (TYPING SPARKS + VICTORY CONFETTI) ====================
    let fxCanvas = null;
    let fxCtx = null;
    let fxParticles = [];
    let fxAnimId = null;

    function ensureFxCanvas() {
        if (fxCanvas) return;
        fxCanvas = document.createElement('canvas');
        fxCanvas.className = 'cq-fx-canvas';
        document.body.appendChild(fxCanvas);
        fxCtx = fxCanvas.getContext('2d');
        function resize() {
            fxCanvas.width = window.innerWidth;
            fxCanvas.height = window.innerHeight;
        }
        resize();
        window.addEventListener('resize', resize);
    }

    function startFxLoop() {
        if (fxAnimId) return;
        function tick() {
            fxCtx.clearRect(0, 0, fxCanvas.width, fxCanvas.height);
            for (let i = fxParticles.length - 1; i >= 0; i--) {
                const p = fxParticles[i];
                p.x += p.vx;
                p.y += p.vy;
                p.vy += p.g;
                p.life -= p.decay;
                if (p.rot !== undefined) p.rot += p.vrot;
                if (p.life <= 0) {
                    fxParticles.splice(i, 1);
                    continue;
                }
                fxCtx.save();
                fxCtx.globalAlpha = Math.max(0, p.life);
                fxCtx.fillStyle = p.color;
                fxCtx.shadowColor = p.color;
                fxCtx.shadowBlur = p.glow || 10;
                if (p.shape === 'rect') {
                    fxCtx.translate(p.x, p.y);
                    fxCtx.rotate(p.rot || 0);
                    fxCtx.fillRect(-p.size / 2, -p.size / 3, p.size, p.size * 0.65);
                } else {
                    fxCtx.beginPath();
                    fxCtx.arc(p.x, p.y, p.size, 0, Math.PI * 2);
                    fxCtx.fill();
                }
                fxCtx.restore();
            }
            if (fxParticles.length > 0) {
                fxAnimId = requestAnimationFrame(tick);
            } else {
                fxAnimId = null;
            }
        }
        fxAnimId = requestAnimationFrame(tick);
    }

    function spawnTypingSparks(x, y, combo) {
        ensureFxCanvas();
        const palette = combo >= 15
            ? ['#ff6b00', '#fb7185', '#facc15', '#00f2fe']
            : ['#00f2fe', '#38bdf8', '#4ade80', '#ff6b00'];
        const count = combo >= 15 ? 10 : 6;
        for (let i = 0; i < count; i++) {
            const angle = Math.random() * Math.PI * 2;
            const speed = 1.2 + Math.random() * (combo >= 15 ? 4.2 : 2.8);
            fxParticles.push({
                x, y,
                vx: Math.cos(angle) * speed,
                vy: Math.sin(angle) * speed - 1.3,
                g: 0.14,
                size: 1.8 + Math.random() * 2.4,
                color: palette[Math.floor(Math.random() * palette.length)],
                life: 1.0,
                decay: 0.032 + Math.random() * 0.025,
                glow: 12,
                shape: 'dot'
            });
        }
        startFxLoop();
    }

    function triggerVictoryBurst(originEl) {
        ensureFxCanvas();
        const rect = originEl ? originEl.getBoundingClientRect() : null;
        const cx = rect ? rect.left + rect.width / 2 : window.innerWidth / 2;
        const cy = rect ? Math.min(rect.top + 80, window.innerHeight * 0.45) : window.innerHeight * 0.35;
        const palette = ['#00f2fe', '#4ade80', '#ff6b00', '#fb7185', '#facc15', '#c084fc'];
        for (let i = 0; i < 95; i++) {
            const angle = -Math.PI / 2 + (Math.random() - 0.5) * Math.PI * 1.4;
            const speed = 4 + Math.random() * 10;
            fxParticles.push({
                x: cx + (Math.random() - 0.5) * 80,
                y: cy + (Math.random() - 0.5) * 30,
                vx: Math.cos(angle) * speed,
                vy: Math.sin(angle) * speed - 2.5,
                g: 0.22,
                size: 5 + Math.random() * 5,
                color: palette[Math.floor(Math.random() * palette.length)],
                life: 1.0,
                decay: 0.011 + Math.random() * 0.008,
                glow: 10,
                shape: 'rect',
                rot: Math.random() * Math.PI,
                vrot: (Math.random() - 0.5) * 0.22
            });
        }
        startFxLoop();
    }

    // ==================== CYBER ESPORTS IDE WRAPPER ====================
    function mountCyberEditor(textarea, opts) {
        if (!textarea || textarea.dataset.cqIdeMounted) return null;
        textarea.dataset.cqIdeMounted = '1';
        const options = Object.assign({
            filename: 'solution.py',
            minHeight: 265,
            onRunShortcut: null,
            onChange: null
        }, opts || {});

        let fxEnabled = true;
        let combo = 0;
        let comboTimer = null;

        // Build IDE shell around existing textarea
        const shell = document.createElement('div');
        shell.className = 'cq-ide-shell';

        const header = document.createElement('div');
        header.className = 'cq-ide-header';
        header.innerHTML = `
            <div style="display:flex; align-items:center;">
                <div class="cq-ide-dots">
                    <span class="cq-ide-dot r"></span>
                    <span class="cq-ide-dot y"></span>
                    <span class="cq-ide-dot g"></span>
                </div>
                <span class="cq-ide-filename">🐍 ${escHtml(options.filename)}</span>
            </div>
            <div class="cq-ide-controls">
                <span class="cq-ide-cursor">Ln 1, Col 1</span>
                <span class="cq-combo-badge">⚡ COMBO x0</span>
                <button type="button" class="cq-ide-mini-btn fx-on" data-act="fx">✨ Hiệu ứng gõ: BẬT</button>
                <button type="button" class="cq-ide-mini-btn" data-act="copy">📋 Copy</button>
            </div>
        `;

        const body = document.createElement('div');
        body.className = 'cq-ide-body';
        body.style.height = options.minHeight + 'px';

        const gutter = document.createElement('div');
        gutter.className = 'cq-ide-gutter';

        const stage = document.createElement('div');
        stage.className = 'cq-ide-stage';

        const activeLineBar = document.createElement('div');
        activeLineBar.className = 'cq-ide-active-line';
        activeLineBar.style.top = '14px';

        const pre = document.createElement('pre');
        pre.className = 'cq-ide-highlight';
        pre.setAttribute('aria-hidden', 'true');

        textarea.parentNode.insertBefore(shell, textarea);
        textarea.className = 'cq-ide-textarea';
        textarea.setAttribute('spellcheck', 'false');
        textarea.setAttribute('autocomplete', 'off');
        textarea.setAttribute('autocorrect', 'off');
        textarea.setAttribute('autocapitalize', 'off');

        stage.appendChild(activeLineBar);
        stage.appendChild(pre);
        stage.appendChild(textarea);
        body.appendChild(gutter);
        body.appendChild(stage);
        shell.appendChild(header);
        shell.appendChild(body);

        const cursorEl = header.querySelector('.cq-ide-cursor');
        const comboEl = header.querySelector('.cq-combo-badge');
        const fxBtn = header.querySelector('[data-act="fx"]');
        const copyBtn = header.querySelector('[data-act="copy"]');

        fxBtn.addEventListener('click', () => {
            fxEnabled = !fxEnabled;
            fxBtn.textContent = fxEnabled ? '✨ Hiệu ứng gõ: BẬT' : '✨ Hiệu ứng gõ: TẮT';
            fxBtn.classList.toggle('fx-on', fxEnabled);
            if (!fxEnabled) shell.classList.remove('overdrive');
        });

        copyBtn.addEventListener('click', () => {
            navigator.clipboard.writeText(textarea.value || '').then(() => {
                copyBtn.textContent = '✅ Đã chép!';
                setTimeout(() => { copyBtn.textContent = '📋 Copy'; }, 1400);
            }).catch(() => {});
        });

        function getCaretLineCol() {
            const pos = textarea.selectionStart || 0;
            const before = textarea.value.slice(0, pos);
            const parts = before.split('\n');
            return { line: parts.length, col: parts[parts.length - 1].length + 1 };
        }

        function updateActiveLineAndGutter() {
            const { line, col } = getCaretLineCol();
            cursorEl.textContent = `Ln ${line}, Col ${col}`;
            const lineHeight = 24;
            activeLineBar.style.top = (14 + (line - 1) * lineHeight - textarea.scrollTop) + 'px';

            const nums = gutter.children;
            for (let i = 0; i < nums.length; i++) {
                nums[i].classList.toggle('active', i === line - 1);
            }
        }

        function syncHighlight() {
            const val = textarea.value || '';
            const lines = val.replace(/\r\n/g, '\n').split('\n');
            pre.innerHTML = lines.map(l => highlightPythonLine(l)).join('\n') + '\n';
            let gHtml = '';
            for (let i = 1; i <= lines.length; i++) {
                gHtml += `<div class="cq-ide-gutter-num">${i}</div>`;
            }
            gutter.innerHTML = gHtml;
            pre.scrollTop = textarea.scrollTop;
            pre.scrollLeft = textarea.scrollLeft;
            gutter.scrollTop = textarea.scrollTop;
            updateActiveLineAndGutter();
        }

        function bumpComboAndSpark() {
            if (!fxEnabled) return;
            combo++;
            comboEl.textContent = combo >= 15 ? `🔥 OVERDRIVE x${combo}` : `⚡ COMBO x${combo}`;
            comboEl.classList.toggle('hot', combo >= 5 && combo < 15);
            comboEl.classList.toggle('fire', combo >= 15);
            comboEl.classList.add('pop');
            shell.classList.toggle('overdrive', combo >= 15);
            setTimeout(() => comboEl.classList.remove('pop'), 110);

            clearTimeout(comboTimer);
            comboTimer = setTimeout(() => {
                combo = 0;
                comboEl.textContent = '⚡ COMBO x0';
                comboEl.classList.remove('hot', 'fire');
                shell.classList.remove('overdrive');
            }, 2200);

            // Compute exact caret screen position (monospace font 13.5px => ~8.1px char width)
            const rect = textarea.getBoundingClientRect();
            const { line, col } = getCaretLineCol();
            const charW = 8.12;
            const sx = Math.min(rect.right - 14, Math.max(rect.left + 18, rect.left + 16 + (col - 1) * charW - textarea.scrollLeft));
            const sy = Math.min(rect.bottom - 10, Math.max(rect.top + 18, rect.top + 14 + (line - 0.5) * 24 - textarea.scrollTop));
            spawnTypingSparks(sx, sy, combo);
        }

        textarea.addEventListener('focus', () => shell.classList.add('focused'));
        textarea.addEventListener('blur', () => shell.classList.remove('focused', 'overdrive'));
        textarea.addEventListener('scroll', () => {
            pre.scrollTop = textarea.scrollTop;
            pre.scrollLeft = textarea.scrollLeft;
            gutter.scrollTop = textarea.scrollTop;
            updateActiveLineAndGutter();
        });
        textarea.addEventListener('click', updateActiveLineAndGutter);
        textarea.addEventListener('keyup', updateActiveLineAndGutter);

        textarea.addEventListener('input', () => {
            syncHighlight();
            bumpComboAndSpark();
            if (typeof options.onChange === 'function') options.onChange(textarea.value);
        });

        const PAIRS = { '(': ')', '[': ']', '{': '}', '"': '"', "'": "'" };
        textarea.addEventListener('keydown', function (e) {
            if (e.key === 'Tab') {
                e.preventDefault();
                const start = this.selectionStart;
                const end = this.selectionEnd;
                this.value = this.value.substring(0, start) + '    ' + this.value.substring(end);
                this.selectionStart = this.selectionEnd = start + 4;
                syncHighlight();
                bumpComboAndSpark();
                if (typeof options.onChange === 'function') options.onChange(this.value);
            } else if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                if (typeof options.onRunShortcut === 'function') options.onRunShortcut();
            } else if (e.key === 'Enter') {
                // Smart Python Auto-Indent!
                const start = this.selectionStart;
                const end = this.selectionEnd;
                const before = this.value.slice(0, start);
                const lastLine = before.split('\n').pop() || '';
                const baseIndent = (lastLine.match(/^(\s*)/) || ['', ''])[1];
                const extra = /:\s*(#.*)?$/.test(lastLine.trimEnd()) ? '    ' : '';
                const insert = '\n' + baseIndent + extra;
                e.preventDefault();
                this.value = this.value.slice(0, start) + insert + this.value.slice(end);
                this.selectionStart = this.selectionEnd = start + insert.length;
                syncHighlight();
                bumpComboAndSpark();
                if (typeof options.onChange === 'function') options.onChange(this.value);
            } else if (PAIRS[e.key] && this.selectionStart === this.selectionEnd && !e.ctrlKey && !e.metaKey) {
                const start = this.selectionStart;
                const nextChar = this.value[start] || '';
                if (!nextChar || /[\s)\]}:,]/.test(nextChar)) {
                    e.preventDefault();
                    this.value = this.value.slice(0, start) + e.key + PAIRS[e.key] + this.value.slice(start);
                    this.selectionStart = this.selectionEnd = start + 1;
                    syncHighlight();
                    bumpComboAndSpark();
                    if (typeof options.onChange === 'function') options.onChange(this.value);
                }
            }
        });

        syncHighlight();

        return {
            shell,
            sync: syncHighlight,
            setValue(code) {
                textarea.value = code || '';
                syncHighlight();
            }
        };
    }

    function formatInlineCode(text) {
        return escHtml(text)
            .replace(/\*\*([^*]+)\*\*/g, '<strong style="color:#fff;">$1</strong>')
            .replace(/`([^`]+)`/g, '<code style="background:rgba(0,242,254,0.12); color:#7dd3fc; padding:1px 5px; border-radius:4px; font-family:\'Fira Code\',monospace; font-size:12px;">$1</code>');
    }

    function renderCompletedCodeHTML(code, problemMeta, opts) {
        const options = Object.assign({
            title: 'CODE HOÀN THÀNH (LỜI GIẢI CHUẨN)',
            showApplyBtn: true,
            showAnalyzeBtn: true,
            startBlurred: false
        }, opts || {});

        const lines = String(code || '').replace(/\r\n/g, '\n').trimEnd().split('\n');
        const complexity = (problemMeta && problemMeta.complexity) ? problemMeta.complexity : 'Tối ưu';
        const uid = 'sol_' + Math.random().toString(36).slice(2, 8);

        const codeRows = lines.map((line, idx) => `
            <div class="cq-sol-line">
                <span class="cq-sol-lno">L${idx + 1}</span>
                <span class="cq-sol-code-txt">${highlightPythonLine(line)}</span>
            </div>
        `).join('');

        return `
            <div class="cq-solution-panel" id="${uid}">
                <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:8px; border-bottom:1px solid rgba(74,222,128,0.25); padding-bottom:10px;">
                    <strong style="font-family:'Orbitron','Plus Jakarta Sans',sans-serif; font-size:13.5px; color:#4ade80;">🏆 ${escHtml(options.title)}</strong>
                    <button type="button" class="cq-ide-mini-btn" onclick="(function(btn){ const box = document.getElementById('${uid}_box'); const b = box.classList.toggle('blurred'); btn.textContent = b ? '👁️ Hiện Code' : '🙈 Ẩn Code'; })(this)">${options.startBlurred ? '👁️ Hiện Code' : '🙈 Ẩn Code'}</button>
                </div>
                <div style="font-family:'Fira Code',monospace; font-size:11.5px; color:#fb923c; background:rgba(255,107,0,0.1); border:1px solid rgba(255,107,0,0.3); border-radius:8px; padding:6px 10px;">
                    ⚡ Độ phức tạp chuẩn: <strong style="color:#fff;">${escHtml(complexity)}</strong>
                </div>
                <div class="cq-sol-code-box ${options.startBlurred ? 'blurred' : ''}" id="${uid}_box">
                    <div class="cq-sol-code-inner">${codeRows}</div>
                </div>
                <div style="display:flex; flex-wrap:wrap; gap:8px;">
                    <button type="button" class="cq-ide-mini-btn fx-on" style="flex:1; padding:7px 10px;" onclick="PyArenaRunner._copySolution('${uid}', this)">📋 Sao chép Code</button>
                    ${options.showApplyBtn ? `<button type="button" class="cq-ide-mini-btn" style="flex:1; padding:7px 10px; border-color:rgba(255,107,0,0.5); color:#fb923c; background:rgba(255,107,0,0.12);" onclick="if(window.applyCompletedSolutionToEditor) window.applyCompletedSolutionToEditor()">⚡ Chép vào Editor</button>` : ''}
                </div>
                ${options.showAnalyzeBtn ? `<button type="button" class="cq-ide-mini-btn" style="width:100%; padding:8px 10px; border-color:rgba(0,242,254,0.45); color:#00f2fe;" onclick="if(window.toggleRefDeepAnalysis) window.toggleRefDeepAnalysis(this)">🔬 Phân tích từng dòng lời giải chuẩn</button>` : ''}
                <textarea id="${uid}_raw" style="display:none;">${escHtml(code || '')}</textarea>
            </div>
        `;
    }

    function _copySolution(uid, btn) {
        const rawEl = document.getElementById(uid + '_raw');
        if (!rawEl) return;
        navigator.clipboard.writeText(rawEl.value).then(() => {
            const old = btn.textContent;
            btn.textContent = '✅ Đã sao chép!';
            setTimeout(() => { btn.textContent = old; }, 1400);
        }).catch(() => {});
    }

    function renderAnalysisHTML(analysis, titleLabel) {
        if (!analysis) return '';
        const tagColors = {
            func: 'background:rgba(0,242,254,0.16); color:#00f2fe; border:1px solid rgba(0,242,254,0.45);',
            loop: 'background:rgba(255,107,0,0.18); color:#fb923c; border:1px solid rgba(255,107,0,0.5);',
            branch: 'background:rgba(244,63,94,0.16); color:#fb7185; border:1px solid rgba(244,63,94,0.45);',
            return: 'background:rgba(74,222,128,0.16); color:#4ade80; border:1px solid rgba(74,222,128,0.5);',
            assign: 'background:rgba(168,85,247,0.18); color:#c084fc; border:1px solid rgba(168,85,247,0.45);',
            call: 'background:rgba(250,204,21,0.16); color:#facc15; border:1px solid rgba(250,204,21,0.45);',
            io: 'background:rgba(56,189,248,0.16); color:#38bdf8; border:1px solid rgba(56,189,248,0.4);',
            comment: 'background:rgba(100,116,139,0.2); color:#94a3b8; border:1px solid #334155;',
            normal: 'background:rgba(56,189,248,0.12); color:#7dd3fc; border:1px solid rgba(56,189,248,0.3);'
        };

        const flowHtml = (analysis.flowSteps || []).map((st, idx) => `
            <div style="display:flex; gap:10px; align-items:flex-start; padding:8px 10px; background:rgba(3,6,17,0.75); border:1px solid rgba(0,242,254,0.18); border-radius:10px;">
                <span style="min-width:24px; height:24px; border-radius:50%; background:linear-gradient(135deg,#00d2ff,#ff6b00); color:#030611; font-family:'Orbitron',monospace; font-size:11px; font-weight:900; display:inline-flex; align-items:center; justify-content:center;">${idx + 1}</span>
                <div style="font-size:12.5px; line-height:1.55;">
                    <div style="color:#fff; font-weight:700;">${formatInlineCode(st.title)}</div>
                    <div style="color:#94a3b8; margin-top:2px;">${formatInlineCode(st.detail)}</div>
                </div>
            </div>
        `).join('');

        const linesHtml = (analysis.lines || []).map(l => {
            const exprHtml = (l.exprNotes && l.exprNotes.length)
                ? `<div style="margin-top:5px; padding:5px 8px; background:rgba(255,107,0,0.08); border-left:2px solid #fb923c; border-radius:0 6px 6px 0; font-size:11.5px; color:#fed7aa;">
                    <strong>⚙️ Chi tiết hàm/cú pháp trong dòng:</strong> ${l.exprNotes.map(formatInlineCode).join(' • ')}
                   </div>`
                : '';
            return `
                <div class="cq-ana-line-card" style="display:grid; grid-template-columns:44px 106px 1fr; gap:10px; align-items:start; padding:10px 12px; border-bottom:1px solid rgba(30,48,84,0.55); font-size:12.5px;">
                    <span style="font-family:'Fira Code',monospace; color:#64748b; text-align:right; padding-top:4px;">L${l.no}</span>
                    <span style="font-family:'Fira Code',monospace; font-size:10.5px; font-weight:800; padding:3px 7px; border-radius:6px; text-align:center; ${tagColors[l.kind] || tagColors.normal}">${escHtml(l.tag)}</span>
                    <div style="min-width:0;">
                        <div style="font-family:'Fira Code',monospace; color:#f8fafc; background:#020612; border:1px solid rgba(0,242,254,0.18); padding:6px 10px; border-radius:7px; overflow-x:auto; white-space:pre;">${highlightPythonLine(l.code)}</div>
                        <div style="color:#e2e8f0; margin-top:6px; line-height:1.55;"><strong style="color:#00f2fe;">📌 Nguyên dòng này làm gì:</strong> ${formatInlineCode(l.whatLineDoes)}</div>
                        ${exprHtml}
                        <div style="color:#94a3b8; margin-top:4px; font-size:12px; line-height:1.5;"><strong style="color:#4ade80;">🔗 Kết hợp vào bài:</strong> ${formatInlineCode(l.roleInWhole)}</div>
                    </div>
                </div>
            `;
        }).join('');

        return `
            <div style="background:linear-gradient(160deg, rgba(8,18,40,0.96), rgba(4,9,22,0.99)); border:1.5px solid rgba(0,242,254,0.4); border-radius:18px; padding:18px; box-shadow:0 16px 40px rgba(0,0,0,0.65); display:flex; flex-direction:column; gap:14px;">
                <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:10px; border-bottom:1px solid rgba(0,242,254,0.2); padding-bottom:12px;">
                    <strong style="font-family:'Orbitron','Plus Jakarta Sans',sans-serif; font-size:14.5px; color:#00f2fe;">🔍 ${escHtml(titleLabel || 'PHÂN TÍCH TỪNG DÒNG CODE')}</strong>
                    <div style="display:flex; flex-wrap:wrap; gap:8px; font-family:'Fira Code',monospace; font-size:11.5px;">
                        <span style="background:rgba(0,242,254,0.14); border:1px solid rgba(0,242,254,0.4); color:#00f2fe; padding:3px 9px; border-radius:7px;">Big-O: <strong>${escHtml(analysis.estimatedBigO)}</strong></span>
                        <span style="background:rgba(255,107,0,0.14); border:1px solid rgba(255,107,0,0.4); color:#fb923c; padding:3px 9px; border-radius:7px;">${analysis.codeLines} dòng lệnh</span>
                        <span style="background:rgba(74,222,128,0.14); border:1px solid rgba(74,222,128,0.4); color:#4ade80; padding:3px 9px; border-radius:7px;">Độ sâu vòng lặp: ${analysis.maxLoopDepth}</span>
                    </div>
                </div>

                <!-- PHẦN 1: HÀM NÀY LÀM GÌ & LUỒNG KẾT HỢP THÀNH 1 BÀI -->
                <div style="background:linear-gradient(135deg, rgba(0,242,254,0.08), rgba(255,107,0,0.06)); border:1px solid rgba(0,242,254,0.28); border-radius:12px; padding:14px;">
                    <div style="font-family:'Orbitron','Plus Jakarta Sans',sans-serif; font-size:12.5px; font-weight:800; color:#fb923c; margin-bottom:6px;">🧠 1. TỔNG QUAN: HÀM NÀY LÀM GÌ & CÁC BƯỚC KẾT HỢP THÀNH BÀI</div>
                    <div style="font-size:13px; color:#e2e8f0; line-height:1.6; margin-bottom:10px;">${formatInlineCode(analysis.overviewText)}</div>
                    ${flowHtml ? `<div style="display:grid; grid-template-columns:repeat(auto-fit, minmax(240px, 1fr)); gap:8px;">${flowHtml}</div>` : ''}
                </div>

                ${(analysis.strengths && analysis.strengths.length) ? `<div style="background:rgba(74,222,128,0.1); border-left:3px solid #4ade80; padding:9px 12px; border-radius:0 8px 8px 0; font-size:12.5px; color:#bbf7d0;"><strong>✅ Điểm mạnh:</strong> ${analysis.strengths.map(formatInlineCode).join(' • ')}</div>` : ''}
                ${(analysis.tips && analysis.tips.length) ? `<div style="background:rgba(255,107,0,0.1); border-left:3px solid #fb923c; padding:9px 12px; border-radius:0 8px 8px 0; font-size:12.5px; color:#fed7aa;"><strong>💡 Gợi ý tối ưu:</strong> ${analysis.tips.map(formatInlineCode).join(' • ')}</div>` : ''}

                <!-- PHẦN 2: GIẢI THÍCH CHI TIẾT TỪNG DÒNG -->
                <div>
                    <div style="font-family:'Orbitron','Plus Jakarta Sans',sans-serif; font-size:12.5px; font-weight:800; color:#00f2fe; margin-bottom:8px;">🔬 2. GIẢI THÍCH CHI TIẾT TỪNG DÒNG CODE (L1 → HẾT BÀI)</div>
                    <div style="background:#040814; border:1px solid rgba(30,48,84,0.85); border-radius:12px; max-height:460px; overflow-y:auto;">
                        ${linesHtml || '<div style="padding:16px; color:#94a3b8; font-size:13px;">Chưa có dòng code nào để phân tích.</div>'}
                    </div>
                </div>
            </div>
        `;
    }

    function enhanceEditorTextarea(textarea, onRunShortcut) {
        if (!textarea) return;
        textarea.addEventListener('keydown', function (e) {
            if (e.key === 'Tab') {
                e.preventDefault();
                const start = this.selectionStart;
                const end = this.selectionEnd;
                this.value = this.value.substring(0, start) + '    ' + this.value.substring(end);
                this.selectionStart = this.selectionEnd = start + 4;
            } else if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                e.preventDefault();
                if (typeof onRunShortcut === 'function') onRunShortcut();
            }
        });
    }

    global.PyArenaRunner = {
        ensurePyodide,
        runPythonCode,
        gradePythonChallenge,
        analyzePythonCode,
        analyzePythonCodeInstant,
        renderAnalysisHTML,
        renderCompletedCodeHTML,
        highlightPythonLine,
        highlightPythonCode,
        mountCyberEditor,
        triggerVictoryBurst,
        enhanceEditorTextarea,
        _copySolution
    };
})(window);
