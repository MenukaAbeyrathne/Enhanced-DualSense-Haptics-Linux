#!/usr/bin/env python3
"""Fake bridge child used by the hub integration test (no hardware needed).

Implements the same newline-delimited JSON control protocol as the real Go
bridge binaries (status, ping, set_override, clear_override, shutdown) and
exits with code 10 when a "disconnect" marker file appears, simulating a
controller unplug.
"""
import json
import os
import socket
import sys
import threading
import time

sock_path = None
args = sys.argv[1:]
for i, a in enumerate(args):
    if a == "--control-socket" and i + 1 < len(args):
        sock_path = args[i + 1]

config_dir = os.environ.get("EDS_CONFIG_DIR", "/tmp")
override_path = os.path.join(config_dir, "gui_override.json")
disconnect_marker = os.environ.get("EDS_FAKE_DISCONNECT_FILE", "/tmp/eds-fake-disconnect")
stop_event = threading.Event()

state_lock = threading.Lock()


def base_settings():
    return {
        "schema": 3,
        "haptics": {"master_percent": 100, "surface_percent": 100, "impact_percent": 100},
        "adaptive_triggers": {"l2_brake_percent": 100, "abs_percent": 100, "r2_throttle_percent": 100, "r2_effects_percent": 100},
        "lighting": {"enabled": True, "brightness_percent": 100},
    }


override = {}


def load_override():
    set_override(json.load(open(override_path))) if os.path.exists(override_path) else None


def set_override(obj):
    with state_lock:
        override.clear()
        override.update(obj or {})


def clear_override():
    with state_lock:
        override.clear()
    try:
        os.remove(override_path)
    except FileNotFoundError:
        pass


def effective():
    s = base_settings()
    with state_lock:
        o = dict(override)
    if not o:
        return s
    mapping = [
        ("haptics_master", "haptics", "master_percent"),
        ("haptics_surface", "haptics", "surface_percent"),
        ("haptics_impact", "haptics", "impact_percent"),
        ("l2_brake", "adaptive_triggers", "l2_brake_percent"),
        ("abs", "adaptive_triggers", "abs_percent"),
        ("r2_throttle", "adaptive_triggers", "r2_throttle_percent"),
        ("r2_effects", "adaptive_triggers", "r2_effects_percent"),
    ]
    for prefix, section, key in mapping:
        enabled = o.get(prefix + "_enabled")
        percent = o.get(prefix + "_percent")
        if enabled is False:
            s[section][key] = 0
        elif percent is not None:
            s[section][key] = max(0, min(200, int(percent)))
    if o.get("lighting_enabled") is not None:
        s["lighting"]["enabled"] = bool(o["lighting_enabled"])
    if o.get("lighting_brightness_percent") is not None:
        s["lighting"]["brightness_percent"] = max(0, min(100, int(o["lighting_brightness_percent"])))
    return s


def status():
    s = effective()
    with state_lock:
        o = dict(override)
    return {
        "kind": "bridge",
        "ok": True,
        "version": "fake-1.0",
        "transport": "USB",
        "controller": {"connected": True, "product": "DualSense Wireless Controller (simulated)", "path": "/dev/hidraw-sim", "product_id": "0x0CE6", "transport": "USB"},
        "beamng": {"telemetry_connected": True, "last_packet_age_ms": 16},
        "haptics": {"block_rms": 0.12, "block_peak": 0.3, "non_silent": 1, "voices": 0, "queue_frames": 240},
        "triggers": {"l2_mode": 2, "l2_start_strength": 12, "l2_end_strength": 12, "l2_amplitude": 0, "r2_mode": 1, "r2_start_strength": 12, "r2_end_strength": 12, "r2_amplitude": 0},
        "lighting": {"led_status": "progress", "rgb": [12, 200, 40]},
        "speaker": {"enabled": True, "volume": 70},
        "settings": s,
        "override": o,
        "override_active": bool(o),
        "diagnostics": {"hid_writes": 1234, "hid_keepalive_writes": 60, "audio_buffer_ms": 12.5, "audio_errors": 0, "config_dir": config_dir, "uptime_seconds": int(time.time() - start_time), "override_path": override_path, "override_summary": "test"},
        "errors": [],
        "updated_ms": int(time.time() * 1000),
    }


def handle(conn):
    try:
        data = b""
        while b"\n" not in data:
            chunk = conn.recv(65536)
            if not chunk:
                return
            data += chunk
        req = json.loads(data.split(b"\n", 1)[0])
        cmd = req.get("cmd")
        if cmd in ("ping", "status"):
            resp = status()
        elif cmd == "set_override":
            set_override(req.get("override") or {})
            resp = status()
        elif cmd == "clear_override":
            clear_override()
            resp = status()
        elif cmd == "shutdown":
            resp = {"ok": True}
            stop_event.set()
        else:
            resp = {"ok": False, "error": "unknown command"}
        resp["id"] = req.get("id", "")
        conn.sendall((json.dumps(resp) + "\n").encode())
    except Exception as exc:  # noqa: BLE001
        try:
            conn.sendall((json.dumps({"ok": False, "error": str(exc)}) + "\n").encode())
        except OSError:
            pass
    finally:
        conn.close()


def watcher():
    while not stop_event.is_set():
        if os.path.exists(disconnect_marker):
            os._exit(10)
        time.sleep(0.1)


start_time = time.time()
if not sock_path:
    sys.stderr.write("fake bridge: --control-socket required\n")
    sys.exit(2)
# Optional slow startup to exercise the hub socket-readiness handling.
try:
    start_delay = float(os.environ.get("EDS_FAKE_START_DELAY", "0") or 0)
except ValueError:
    start_delay = 0.0
if start_delay > 0:
    print("fake bridge: starting slowly (%ss delay before control socket)" % start_delay, flush=True)
    time.sleep(start_delay)
try:
    os.remove(sock_path)
except FileNotFoundError:
    pass
if os.path.exists(override_path):
    try:
        set_override(json.load(open(override_path)))
    except Exception:  # noqa: BLE001
        pass
server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
server.bind(sock_path)
try:
    os.chmod(sock_path, 0o600)
except OSError:
    pass
server.listen(8)
server.settimeout(0.2)
threading.Thread(target=watcher, daemon=True).start()
print("fake bridge listening on", sock_path, flush=True)
while not stop_event.is_set():
    try:
        conn, _ = server.accept()
    except socket.timeout:
        continue
    threading.Thread(target=handle, args=(conn,), daemon=True).start()
sys.exit(0)
