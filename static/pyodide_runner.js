// PyArena Interactive Python Runner (Pyodide WebAssembly)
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

    // testCases: [{ name: string, check: string }]
    // Each test `check` is Python code executed in the same namespace after user's code; raise AssertionError to fail.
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
    "allPassed": (not _compile_err) and len(_results) > 0 and all(r["passed"] for r in _results)
})
`;
        const raw = await py.runPythonAsync(grader);
        const res = JSON.parse(raw);
        res.ms = Math.round(performance.now() - start);
        return res;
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
        enhanceEditorTextarea
    };
})(window);
