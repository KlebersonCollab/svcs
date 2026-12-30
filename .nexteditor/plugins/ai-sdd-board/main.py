"""AI-SDD Board plugin for NextEditor.

Provides live visibility into .specs/ and .agents/ (STATE, ROADMAP, ADRs,
features, MetaGPT SOP tasks, knowledge base, and memory graph).
"""
import json
import os
import re
import socket
import subprocess
import time
import webbrowser
import nexteditor


TASK_ROW_RE = re.compile(
    r"^\|\s*\[(x|X| )\]\s*\|\s*(TASK-\d+)\s*\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|"
)


def find_repo_root():
    """Locate the repository root containing .specs from editor.folder or cwd."""
    candidates = [editor.folder, os.getcwd()]
    for start in candidates:
        if not start:
            continue
        cur = os.path.abspath(start)
        for _ in range(6):
            if os.path.isdir(os.path.join(cur, ".specs")):
                return cur
            parent = os.path.dirname(cur)
            if parent == cur:
                break
            cur = parent
    return os.getcwd()


ROOT = find_repo_root()
_CACHE = {"ts": 0.0, "data": None}
_DASHBOARD_PROC = None


def rel_path(abs_path):
    return os.path.relpath(abs_path, ROOT).replace(os.sep, "/")


def open_in_editor(path, line=1):
    try:
        editor.call("open", path=rel_path(path), line=line)
    except nexteditor.EditorError as exc:
        editor.warn(f"Could not open {path}: {exc}")


def read_text(path):
    try:
        with open(path, "r", encoding="utf-8") as handle:
            return handle.read()
    except OSError:
        return ""


def parse_state_summary():
    state_path = os.path.join(ROOT, ".specs", "project", "STATE.md")
    text = read_text(state_path)
    current_task = "Not set"
    progress = "-"
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("- **Current Task**:"):
            current_task = stripped.split(":", 1)[1].strip()
        elif stripped.startswith("- **Progress**:"):
            progress = stripped.split(":", 1)[1].strip()
    return {
        "exists": bool(text),
        "path": state_path,
        "current_task": current_task,
        "progress": progress,
    }


def parse_adrs():
    adr_dir = os.path.join(ROOT, ".specs", "project", "ADRs")
    adrs = []
    if not os.path.isdir(adr_dir):
        return adrs
    for name in sorted(os.listdir(adr_dir)):
        if not name.endswith(".md"):
            continue
        full = os.path.join(adr_dir, name)
        lines = read_text(full).splitlines()
        title = name[:-3]
        status = "Unknown"
        for idx, line in enumerate(lines):
            if line.startswith("# "):
                title = line[2:].strip()
            elif line.strip() == "## Status" and idx + 1 < len(lines):
                status = lines[idx + 1].strip() or "Unknown"
                break
        adrs.append({"name": name, "title": title, "status": status, "path": full})
    return adrs


def parse_feature_tasks(tasks_path):
    tasks = []
    for lineno, line in enumerate(read_text(tasks_path).splitlines(), 1):
        match = TASK_ROW_RE.match(line.strip())
        if not match:
            continue
        done = match.group(1).lower() == "x"
        tasks.append({
            "done": done,
            "id": match.group(2).strip(),
            "type": match.group(3).strip(),
            "desc": match.group(4).strip(),
            "line": lineno,
        })
    return tasks


def parse_spec_verdict(report_path):
    text = read_text(report_path)
    if not text:
        return "Unreviewed"
    for line in text.splitlines():
        if "Review Verdict:" in line:
            return line.split("Review Verdict:", 1)[1].strip().strip("* ")
    return "Reviewed"


def parse_features():
    feat_dir = os.path.join(ROOT, ".specs", "features")
    features = []
    if not os.path.isdir(feat_dir):
        return features
    for name in sorted(os.listdir(feat_dir)):
        full = os.path.join(feat_dir, name)
        if not os.path.isdir(full):
            continue
        plan_path = os.path.join(full, "plan.md")
        spec_path = os.path.join(full, "spec.md")
        tasks_path = os.path.join(full, "tasks.md")
        report_path = os.path.join(full, "spec-review-report.md")
        tasks = parse_feature_tasks(tasks_path)
        done_count = sum(1 for t in tasks if t["done"])
        features.append({
            "id": name,
            "plan": plan_path if os.path.isfile(plan_path) else None,
            "spec": spec_path if os.path.isfile(spec_path) else None,
            "tasks_path": tasks_path if os.path.isfile(tasks_path) else None,
            "tasks": tasks,
            "done": done_count,
            "total": len(tasks),
            "verdict": parse_spec_verdict(report_path),
        })
    return features


def count_knowledge_and_memory():
    patterns_dir = os.path.join(ROOT, ".specs", "knowledge", "patterns")
    anti_dir = os.path.join(ROOT, ".specs", "knowledge", "anti-patterns")
    mem_path = os.path.join(ROOT, ".agents", "memory", "memory_graph.jsonl")

    patterns = len([f for f in os.listdir(patterns_dir) if f.endswith(".md")]) if os.path.isdir(patterns_dir) else 0
    anti_patterns = len([f for f in os.listdir(anti_dir) if f.endswith(".md")]) if os.path.isdir(anti_dir) else 0

    entities = 0
    for line in read_text(mem_path).splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            rec = json.loads(line)
            if rec.get("type") == "entity" and rec.get("status", "active") == "active":
                entities += 1
        except json.JSONDecodeError:
            continue

    return {"patterns": patterns, "anti_patterns": anti_patterns, "entities": entities}


def load_snapshot(force=False):
    now = time.monotonic()
    if not force and _CACHE["data"] is not None and (now - _CACHE["ts"]) < 2.0:
        return _CACHE["data"]

    state = parse_state_summary()
    adrs = parse_adrs()
    features = parse_features()
    km = count_knowledge_and_memory()

    total_tasks = sum(f["total"] for f in features)
    done_tasks = sum(f["done"] for f in features)

    data = {
        "state": state,
        "adrs": adrs,
        "features": features,
        "done_tasks": done_tasks,
        "total_tasks": total_tasks,
        "km": km,
    }
    _CACHE["ts"] = now
    _CACHE["data"] = data
    update_status_bar(data)
    return data


def update_status_bar(data):
    label = (
        f"SDD: {len(data['features'])} specs | "
        f"{data['done_tasks']}/{data['total_tasks']} tasks | "
        f"{len(data['adrs'])} ADRs"
    )
    editor.status(
        label,
        detail=f"Current: {data['state']['current_task']} (click to open STATE.md)",
        run=lambda: open_in_editor(data["state"]["path"]),
    )


def draw_overview(ui):
    data = load_snapshot()
    state = data["state"]
    km = data["km"]

    ui.text(f"Task: {state['current_task']}")
    ui.value("Features", len(data["features"]))
    ui.value("Tasks Done", f"{data['done_tasks']}/{data['total_tasks']}")
    ui.value("ADRs", len(data["adrs"]))
    ui.value("Knowledge", f"{km['patterns']} patterns / {km['anti_patterns']} anti-patterns")
    ui.value("Memory Entities", km["entities"])

    ui.text("--- Project Docs ---")
    if ui.button("Open Visual Cockpit (localhost:3000)"):
        cmd_open_dashboard()
    if ui.button("Sync SDD to Editor Board"):
        cmd_sync_board()
    for doc_name in ("STATE.md", "ROADMAP.md", "PROJECT.md", "CONTEXT.md"):
        doc_path = os.path.join(ROOT, ".specs", "project", doc_name)
        if os.path.isfile(doc_path) and ui.button(f"Open {doc_name}"):
            open_in_editor(doc_path)

    if data["adrs"]:
        ui.text("--- ADRs ---")
        for adr in data["adrs"]:
            if ui.button(f"[{adr['status']}] {adr['name']}"):
                open_in_editor(adr["path"])


def draw_features(ui):
    data = load_snapshot()
    features = data["features"]
    if not features:
        return ui.text("No features found in .specs/features/")

    show_done = int(ui.slider("Show done tasks (0=No, 1=Yes)", 0, 0, 1)) == 1
    for feat in features:
        ui.text(f"== {feat['id']} ({feat['done']}/{feat['total']}) [{feat['verdict']}] ==")
        if feat["plan"] and ui.button(f"{feat['id']}: plan.md"):
            open_in_editor(feat["plan"])
        if feat["spec"] and ui.button(f"{feat['id']}: spec.md"):
            open_in_editor(feat["spec"])
        if feat["tasks_path"] and ui.button(f"{feat['id']}: tasks.md"):
            open_in_editor(feat["tasks_path"])

        for task in feat["tasks"]:
            if task["done"] and not show_done:
                continue
            mark = "x" if task["done"] else " "
            label = f"  [{mark}] {task['id']} ({task['type']}): {task['desc'][:56]}"
            if feat["tasks_path"] and ui.button(label):
                open_in_editor(feat["tasks_path"], line=task["line"])


def cmd_refresh():
    data = load_snapshot(force=True)
    editor.log(
        f"SDD refreshed: {len(data['features'])} features, "
        f"{data['done_tasks']}/{data['total_tasks']} tasks, {len(data['adrs'])} ADRs"
    )


def cmd_verify():
    script = os.path.join(ROOT, ".agents", "scripts", "verify-sdd-integrity.js")
    if not os.path.isfile(script):
        return editor.warn("verify-sdd-integrity.js not found")
    proc = subprocess.run(
        ["node", script],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    output = (proc.stdout or proc.stderr or "").strip()
    if proc.returncode == 0:
        editor.log(output)
    else:
        editor.warn(output)


def cmd_open_state():
    open_in_editor(os.path.join(ROOT, ".specs", "project", "STATE.md"))


def is_port_open(port):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.settimeout(0.3)
        return sock.connect_ex(("127.0.0.1", port)) == 0


def ensure_dashboard_running():
    global _DASHBOARD_PROC
    script = os.path.join(ROOT, ".agents", "scripts", "serve-dashboard.js")
    if not os.path.isfile(script):
        return False
    if is_port_open(3000):
        return True
    flags = getattr(subprocess, "CREATE_NO_WINDOW", 0)
    _DASHBOARD_PROC = subprocess.Popen(
        ["node", script],
        cwd=ROOT,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        creationflags=flags,
    )
    return True


def stop_dashboard():
    global _DASHBOARD_PROC
    if _DASHBOARD_PROC is not None and _DASHBOARD_PROC.poll() is None:
        _DASHBOARD_PROC.terminate()
        _DASHBOARD_PROC = None


def cmd_open_dashboard():
    if not ensure_dashboard_running():
        return editor.warn("serve-dashboard.js not found")
    time.sleep(0.3)
    webbrowser.open("http://localhost:3000")
    editor.log("Opened SDD Visual Cockpit at http://localhost:3000")


def cmd_sync_board():
    data = load_snapshot(force=True)
    features = data["features"]
    pending_features = [f for f in features if f["done"] < f["total"]]
    active = pending_features[0] if pending_features else (features[0] if features else None)

    work = []
    if active:
        next_task = next((t for t in active["tasks"] if not t["done"]), None)
        task_text = f"{next_task['id']}: {next_task['desc']}" if next_task else "All tasks complete"
        work.append({
            "title": active["id"],
            "text": task_text,
            "agent": "sdd-planner",
        })

    queue = [
        f"{f['id']} ({f['done']}/{f['total']} tasks)"
        for f in pending_features[1:]
    ]
    lines = [
        {"text": f"Specs: {len(features)} ({sum(1 for f in features if 'OK' in f['verdict'])} reviewed)", "look": "good"},
        {"text": f"Tasks: {data['done_tasks']}/{data['total_tasks']} done", "look": "good" if data["done_tasks"] == data["total_tasks"] else "warning"},
        {"text": f"ADRs: {len(data['adrs'])} accepted", "look": "good"},
    ]
    try:
        editor.call("board", work=work, queue=queue, lines=lines)
        editor.log("Synced SDD state to NextEditor Board")
    except nexteditor.EditorError as exc:
        editor.warn(f"Could not sync Board: {exc}")


editor.command(
    id="ai-sdd-board.refresh",
    title="SDD: Refresh Board",
    detail="Reloads .specs and .agents state and updates status bar",
    run=cmd_refresh,
)
editor.command(
    id="ai-sdd-board.verify",
    title="SDD: Verify Integrity",
    detail="Runs verify-sdd-integrity.js and logs the result",
    run=cmd_verify,
)
editor.command(
    id="ai-sdd-board.open_state",
    title="SDD: Open STATE.md",
    detail="Opens .specs/project/STATE.md in the editor",
    run=cmd_open_state,
)
editor.command(
    id="ai-sdd-board.dashboard",
    title="SDD: Open Visual Cockpit",
    detail="Starts serve-dashboard.js and opens http://localhost:3000",
    run=cmd_open_dashboard,
)
editor.command(
    id="ai-sdd-board.sync_board",
    title="SDD: Sync to Editor Board",
    detail="Pushes current SDD features, tasks, and ADRs to NextEditor's Board",
    run=cmd_sync_board,
)

editor.on("unload", stop_dashboard)
editor.panel(title="SDD Overview", draw=draw_overview)
editor.panel(title="SDD Features & Tasks", draw=draw_features)

ensure_dashboard_running()
load_snapshot(force=True)
