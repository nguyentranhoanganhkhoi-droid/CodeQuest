// CodeQuest 4.0 Interactive Python Runner & AST Line-by-Line Code Analyzer (Pyodide WebAssembly)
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

    // Line-by-Line Python AST Analyzer (runs real Python ast inside Pyodide!)
    async function analyzePythonCode(code, onStatus) {
        const py = await ensurePyodide(onStatus);
        py.globals.set('_analyze_src', code || '');

        const analyzerScript = `
import ast, json

src = _analyze_src
raw_lines = src.splitlines()
summary = {
    "valid": True,
    "syntaxError": "",
    "totalLines": len(raw_lines),
    "codeLines": 0,
    "commentLines": 0,
    "functions": [],
    "maxLoopDepth": 0,
    "estimatedBigO": "O(1)",
    "strengths": [],
    "tips": [],
    "lines": []
}

try:
    tree = ast.parse(src)
except SyntaxError as se:
    summary["valid"] = False
    summary["syntaxError"] = f"Lỗi cú pháp tại dòng {se.lineno}: {se.msg}"
    for idx, line in enumerate(raw_lines, 1):
        stripped = line.strip()
        tag = "Lỗi cú pháp" if idx == se.lineno else ("Ghi chú" if stripped.startswith("#") else ("Trống" if not stripped else "Code"))
        exp = f"❌ Lỗi cú pháp ở dòng này: {se.msg}" if idx == se.lineno else ("Dòng ghi chú giải thích." if stripped.startswith("#") else ("Dòng trống phân tách." if not stripped else "Chưa phân tích được do lỗi cú pháp."))
        summary["lines"].append({"no": idx, "code": line, "tag": tag, "kind": "error" if idx == se.lineno else "normal", "explain": exp})
    tree = None

if tree is not None:
    line_nodes = {}
    has_sort = False
    has_comp = False
    has_set_dict = False
    has_recursion = False
    has_print = False
    has_range_len = False
    func_names = set()

    for n in ast.walk(tree):
        if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)):
            func_names.add(n.name)

    def safe_unparse(node):
        try:
            return ast.unparse(node)
        except Exception:
            return "..."

    def walk_depth(node, loop_depth=0):
        nonlocal has_sort, has_comp, has_set_dict, has_recursion, has_print, has_range_len
        is_loop = isinstance(node, (ast.For, ast.AsyncFor, ast.While))
        cur_depth = loop_depth + (1 if is_loop else 0)
        if cur_depth > summary["maxLoopDepth"]:
            summary["maxLoopDepth"] = cur_depth

        if isinstance(node, (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)):
            has_comp = True
            if loop_depth + 1 > summary["maxLoopDepth"]:
                summary["maxLoopDepth"] = loop_depth + 1
        if isinstance(node, (ast.Set, ast.Dict)):
            has_set_dict = True
        if isinstance(node, ast.Call):
            fn_str = safe_unparse(node.func)
            if fn_str in ("set", "dict"):
                has_set_dict = True
            if fn_str == "sorted" or fn_str.endswith(".sort"):
                has_sort = True
            if fn_str == "print":
                has_print = True
            if fn_str == "range" and len(node.args) == 1 and isinstance(node.args[0], ast.Call) and safe_unparse(node.args[0].func) == "len":
                has_range_len = True
            if fn_str in func_names:
                has_recursion = True

        lineno = getattr(node, "lineno", None)
        if lineno is not None and isinstance(node, ast.stmt) and lineno not in line_nodes:
            line_nodes[lineno] = (node, cur_depth)

        for child in ast.iter_child_nodes(node):
            walk_depth(child, cur_depth)

    walk_depth(tree, 0)

    def describe_stmt(node, depth):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            args = [a.arg for a in node.args.args]
            if node.args.vararg: args.append("*" + node.args.vararg.arg)
            if node.args.kwarg: args.append("**" + node.args.kwarg.arg)
            prefix = "hàm bất đồng bộ (async)" if isinstance(node, ast.AsyncFunctionDef) else "hàm"
            summary["functions"].append(node.name)
            return ("Hàm", "func", f"Khai báo {prefix} '{node.name}' với tham số ({', '.join(args) if args else 'không tham số'}).")
        if isinstance(node, ast.ClassDef):
            return ("Lớp OOP", "func", f"Định nghĩa lớp (Class) '{node.name}' để mô hình hóa đối tượng.")
        if isinstance(node, ast.Import):
            mods = ", ".join(a.name for a in node.names)
            return ("Import", "meta", f"Nạp thư viện '{mods}' vào chương trình.")
        if isinstance(node, ast.ImportFrom):
            mods = ", ".join(a.name for a in node.names)
            return ("Import", "meta", f"Nạp thành phần '{mods}' từ module '{node.module}'.")
        if isinstance(node, ast.Assign):
            targets = ", ".join(safe_unparse(t) for t in node.targets)
            val = safe_unparse(node.value)
            extra = " (dùng Comprehension ngắn gọn kiểu Pythonic)" if isinstance(node.value, (ast.ListComp, ast.SetComp, ast.DictComp)) else ""
            return ("Gán biến", "assign", f"Gán giá trị '{val}' cho biến/phần tử '{targets}'{extra}.")
        if isinstance(node, ast.AugAssign):
            return ("Cập nhật", "assign", f"Cập nhật tích lũy biến '{safe_unparse(node.target)}' với toán tử kết hợp và giá trị '{safe_unparse(node.value)}'.")
        if isinstance(node, ast.For):
            return ("Vòng lặp", "loop", f"Vòng lặp 'for' duyệt biến '{safe_unparse(node.target)}' trên '{safe_unparse(node.iter)}' (cấp vòng lặp: {depth}).")
        if isinstance(node, ast.While):
            return ("Vòng lặp", "loop", f"Vòng lặp 'while' tiếp tục chạy khi điều kiện '{safe_unparse(node.test)}' còn đúng (cấp vòng lặp: {depth}).")
        if isinstance(node, ast.If):
            return ("Điều kiện", "branch", f"Kiểm tra điều kiện rẽ nhánh '{safe_unparse(node.test)}'; nếu đúng sẽ chạy khối lệnh bên trong.")
        if isinstance(node, ast.Return):
            val = safe_unparse(node.value) if node.value is not None else "None"
            return ("Trả về", "return", f"Kết thúc hàm và trả về giá trị '{val}'.")
        if isinstance(node, ast.Break):
            return ("Điều khiển", "branch", "Thoát ngay lập tức khỏi vòng lặp hiện tại (break).")
        if isinstance(node, ast.Continue):
            return ("Điều khiển", "branch", "Bỏ qua phần còn lại của lượt lặp hiện tại và chuyển sang lượt tiếp theo (continue).")
        if isinstance(node, ast.Pass):
            return ("Giữ chỗ", "meta", "Lệnh rỗng 'pass' giữ chỗ cú pháp — chưa thực thi logic.")
        if isinstance(node, ast.Try):
            return ("Ngoại lệ", "branch", "Bắt đầu khối 'try' để theo dõi và xử lý lỗi runtime an toàn.")
        if isinstance(node, ast.Expr):
            val = safe_unparse(node.value)
            if isinstance(node.value, ast.Yield):
                return ("Generator", "return", f"Tạm dừng generator và phát ra giá trị '{safe_unparse(node.value.value)}' (tiết kiệm RAM).")
            if isinstance(node.value, ast.Call):
                fn = safe_unparse(node.value.func)
                if fn == "print":
                    return ("In kết quả", "io", f"In dữ liệu ra màn hình console: {val}.")
                return ("Gọi hàm", "call", f"Gọi hàm/phương thức '{fn}' -> {val}.")
            return ("Biểu thức", "normal", f"Đánh giá biểu thức: {val}.")
        return ("Câu lệnh", "normal", f"Thực thi lệnh {type(node).__name__}.")

    for idx, line in enumerate(raw_lines, 1):
        stripped = line.strip()
        if not stripped:
            continue
        if stripped.startswith("#"):
            summary["commentLines"] += 1
            summary["lines"].append({"no": idx, "code": line, "tag": "Ghi chú", "kind": "comment", "explain": "Dòng chú thích giúp mã nguồn dễ đọc hơn, Python bỏ qua khi chạy."})
            continue
        summary["codeLines"] += 1
        if idx in line_nodes:
            node, depth = line_nodes[idx]
            tag, kind, exp = describe_stmt(node, depth)
            if stripped.startswith("elif "):
                tag = "Điều kiện"
                exp = f"Nhánh phụ 'elif': kiểm tra thêm điều kiện '{stripped[5:].rstrip(':')}' khi các nhánh trước sai."
        elif stripped.startswith("else:"):
            tag, kind, exp = "Nhánh else", "branch", "Thực thi khối lệnh dự phòng khi tất cả điều kiện 'if/elif' trước đó đều sai."
        elif stripped.startswith("except"):
            tag, kind, exp = "Bắt lỗi", "branch", f"Xử lý ngoại lệ ({stripped.rstrip(':')}) để chương trình không bị dừng đột ngột."
        elif stripped.startswith("finally:"):
            tag, kind, exp = "Finally", "branch", "Khối lệnh luôn được chạy cuối cùng dù có lỗi xảy ra hay không."
        else:
            tag, kind, exp = "Tiếp nối", "normal", "Phần tiếp nối của biểu thức/cấu trúc ở dòng liền trước."
        summary["lines"].append({"no": idx, "code": line, "tag": tag, "kind": kind, "explain": exp})

    # Estimate Big-O
    d = summary["maxLoopDepth"]
    if d == 0:
        summary["estimatedBigO"] = "O(n log n)" if has_sort else ("O(n) / Đệ quy" if has_recursion else "O(1)")
    elif d == 1:
        summary["estimatedBigO"] = "O(n log n)" if has_sort else "O(n)"
    elif d == 2:
        summary["estimatedBigO"] = "O(n²)"
    else:
        summary["estimatedBigO"] = f"O(n^{d})"

    # Strengths & optimization tips
    if has_set_dict:
        summary["strengths"].append("Sử dụng Set / Dictionary giúp tra cứu phần tử đạt tốc độ O(1) trung bình.")
    if has_comp:
        summary["strengths"].append("Áp dụng Comprehension giúp mã nguồn ngắn gọn, chuẩn phong cách Pythonic.")
    if d <= 1 and not has_sort:
        summary["strengths"].append("Cấu trúc vòng lặp gọn nhẹ, tránh lồng vòng lặp gây chậm khi dữ liệu lớn.")
    if summary["commentLines"] > 0:
        summary["strengths"].append("Có chú thích giải thích ý tưởng trong code, dễ đọc và bảo trì.")

    if d >= 2:
        summary["tips"].append("Phát hiện vòng lặp lồng nhau (ước tính O(n²)+): thử cân nhắc dùng Dictionary/Set hoặc sắp xếp để giảm độ phức tạp xuống O(n) / O(n log n).")
    if has_range_len:
        summary["tips"].append("Nên thay 'for i in range(len(arr))' bằng 'for i, val in enumerate(arr)' để code rõ ràng và Pythonic hơn.")
    if has_print:
        summary["tips"].append("Code đang có lệnh print() kiểm thử — khi nộp bài thi chính thức bạn có thể giữ hoặc bỏ print() thừa cho gọn.")
    if not summary["tips"]:
        summary["tips"].append("Cấu trúc code khá sạch sẽ! Hãy so sánh thêm với Lời giải mẫu để học thêm cách tối ưu ngắn gọn hơn.")

json.dumps(summary, ensure_ascii=False)
`;
        const raw = await py.runPythonAsync(analyzerScript);
        return JSON.parse(raw);
    }

    function escHtml(s) {
        return String(s || '').replace(/[&<>"']/g, m => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[m]));
    }

    function renderAnalysisHTML(analysis, titleLabel) {
        if (!analysis) return '';
        const tagColors = {
            func: 'background:rgba(0,242,254,0.16); color:#00f2fe; border:1px solid rgba(0,242,254,0.4);',
            loop: 'background:rgba(255,107,0,0.18); color:#fb923c; border:1px solid rgba(255,107,0,0.45);',
            branch: 'background:rgba(244,63,94,0.16); color:#fb7185; border:1px solid rgba(244,63,94,0.4);',
            return: 'background:rgba(74,222,128,0.16); color:#4ade80; border:1px solid rgba(74,222,128,0.45);',
            assign: 'background:rgba(168,85,247,0.18); color:#c084fc; border:1px solid rgba(168,85,247,0.4);',
            comment: 'background:rgba(100,116,139,0.2); color:#94a3b8; border:1px solid #334155;',
            error: 'background:rgba(239,68,68,0.25); color:#fecaca; border:1px solid #ef4444;',
            normal: 'background:rgba(56,189,248,0.12); color:#7dd3fc; border:1px solid rgba(56,189,248,0.3);'
        };

        const linesHtml = (analysis.lines || []).map(l => `
            <div style="display:grid; grid-template-columns:42px 92px 1fr; gap:10px; align-items:start; padding:8px 10px; border-bottom:1px solid rgba(30,48,84,0.55); font-size:12.5px;">
                <span style="font-family:'Fira Code',monospace; color:#64748b; text-align:right;">L${l.no}</span>
                <span style="font-family:'Fira Code',monospace; font-size:10.5px; font-weight:800; padding:2px 7px; border-radius:6px; text-align:center; ${tagColors[l.kind] || tagColors.normal}">${escHtml(l.tag)}</span>
                <div style="min-width:0;">
                    <div style="font-family:'Fira Code',monospace; color:#e2e8f0; background:#030611; padding:4px 8px; border-radius:6px; overflow-x:auto; white-space:pre;">${escHtml(l.code)}</div>
                    <div style="color:#cbd5e1; margin-top:4px; line-height:1.5;">→ ${escHtml(l.explain)}</div>
                </div>
            </div>
        `).join('');

        return `
            <div style="background:#070e20; border:1.5px solid rgba(0,242,254,0.35); border-radius:16px; padding:18px; display:flex; flex-direction:column; gap:12px;">
                <div style="display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; gap:10px;">
                    <strong style="font-family:'Orbitron','Plus Jakarta Sans',sans-serif; font-size:14.5px; color:#00f2fe;">🔍 ${escHtml(titleLabel || 'PHÂN TÍCH TỪNG DÒNG CODE')}</strong>
                    <div style="display:flex; flex-wrap:wrap; gap:8px; font-family:'Fira Code',monospace; font-size:11.5px;">
                        <span style="background:rgba(0,242,254,0.14); border:1px solid rgba(0,242,254,0.4); color:#00f2fe; padding:3px 9px; border-radius:7px;">Big-O ước tính: <strong>${escHtml(analysis.estimatedBigO)}</strong></span>
                        <span style="background:rgba(255,107,0,0.14); border:1px solid rgba(255,107,0,0.4); color:#fb923c; padding:3px 9px; border-radius:7px;">${analysis.codeLines} dòng code</span>
                        <span style="background:rgba(74,222,128,0.14); border:1px solid rgba(74,222,128,0.4); color:#4ade80; padding:3px 9px; border-radius:7px;">Lồng lặp max: ${analysis.maxLoopDepth}</span>
                    </div>
                </div>
                ${analysis.syntaxError ? `<div style="background:rgba(239,68,68,0.18); border:1px solid #ef4444; color:#fecaca; padding:10px 12px; border-radius:9px; font-size:13px;">${escHtml(analysis.syntaxError)}</div>` : ''}
                ${(analysis.strengths && analysis.strengths.length) ? `<div style="background:rgba(74,222,128,0.1); border-left:3px solid #4ade80; padding:8px 12px; border-radius:0 8px 8px 0; font-size:12.5px; color:#bbf7d0;"><strong>✅ Điểm mạnh:</strong> ${analysis.strengths.map(escHtml).join(' • ')}</div>` : ''}
                ${(analysis.tips && analysis.tips.length) ? `<div style="background:rgba(255,107,0,0.1); border-left:3px solid #fb923c; padding:8px 12px; border-radius:0 8px 8px 0; font-size:12.5px; color:#fed7aa;"><strong>💡 Gợi ý tối ưu:</strong> ${analysis.tips.map(escHtml).join(' • ')}</div>` : ''}
                <div style="background:#040814; border:1px solid rgba(30,48,84,0.8); border-radius:12px; max-height:360px; overflow-y:auto;">
                    ${linesHtml || '<div style="padding:16px; color:#94a3b8; font-size:13px;">Chưa có dòng code nào để phân tích.</div>'}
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
        renderAnalysisHTML,
        enhanceEditorTextarea
    };
})(window);
