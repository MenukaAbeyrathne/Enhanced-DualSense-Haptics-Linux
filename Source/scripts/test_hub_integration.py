#!/usr/bin/env python3
"""Integration test: hub <-> bridge control protocol without DualSense hardware.

Uses the fake bridge child from Source/hub/testdata/fake_bridge.py and the hub
simulated-controller hook (EDS_HUB_SIMULATE_CONTROLLER=USB). It exercises the
same Unix-socket JSON protocol that the Qt GUI uses.

Two sessions are run:
  1. Normal flow: status, override, disconnect/reconnect, stop/start, repeated
     restarts, a GUI client that only closes its connection, and shutdown.
  2. Slow bridge startup: the bridge socket appears late, a stale socket file
     exists before the hub starts, and an override is sent during startup.

Usage: python3 Source/scripts/test_hub_integration.py [path-to-hub-binary]
"""
import json
import os
import shutil
import socket
import stat
import subprocess
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))
SOURCE = os.path.dirname(HERE)
HUB = sys.argv[1] if len(sys.argv) > 1 else os.path.join(SOURCE, "dist", "enhanced-dualsense-hub")
FAKE = os.path.join(SOURCE, "hub", "testdata", "fake_bridge.py")

checks = 0
fails = 0


def check(ok, name):
    global checks, fails
    checks += 1
    if not ok:
        fails += 1
    print(("ok:   " if ok else "FAIL: ") + name, flush=True)


def call(sock_path, cmd, extra=None, timeout=2.0):
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.settimeout(timeout)
    s.connect(sock_path)
    req = {"id": "t", "cmd": cmd}
    if extra:
        req.update(extra)
    s.sendall((json.dumps(req) + "\n").encode())
    data = b""
    while b"\n" not in data:
        chunk = s.recv(262144)
        if not chunk:
            break
        data += chunk
    s.close()
    return json.loads(data.split(b"\n", 1)[0])


def wait_for(sock_path, predicate, timeout=8.0, interval=0.15):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        try:
            last = call(sock_path, "status")
        except OSError:
            time.sleep(interval)
            continue
        if predicate(last):
            return last
        time.sleep(interval)
    return last


def make_stale_socket(path):
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.bind(path)
    s.close()


def socket_mode(path):
    return stat.S_IMODE(os.stat(path).st_mode)


def prepare_session(prefix, start_delay=""):
    tmp = tempfile.mkdtemp(prefix=prefix)
    bin_dir = os.path.join(tmp, "bin")
    res_dir = os.path.join(tmp, "res")
    cfg_dir = os.path.join(tmp, "config")
    run_dir = os.path.join(tmp, "run")
    for d in (bin_dir, res_dir, cfg_dir, run_dir):
        os.makedirs(d, exist_ok=True)
    for name in ("enhanced-dualsense-usb", "enhanced-dualsense-bluetooth"):
        shutil.copy(FAKE, os.path.join(bin_dir, name))
        os.chmod(os.path.join(bin_dir, name), 0o755)

    sock_path = os.path.join(run_dir, "control.sock")
    disconnect_file = os.path.join(tmp, "disconnect")
    env = dict(os.environ)
    env.update({
        "EDS_HUB_SIMULATE_CONTROLLER": "USB",
        "EDS_CONFIG_DIR": cfg_dir,
        "EDS_FAKE_DISCONNECT_FILE": disconnect_file,
    })
    env.pop("EDS_FAKE_START_DELAY", None)
    if start_delay:
        env["EDS_FAKE_START_DELAY"] = start_delay
    log_path = os.path.join(tmp, "hub.log")
    log = open(log_path, "w")
    proc = subprocess.Popen(
        [HUB, "--socket", sock_path, "--usb-bin", os.path.join(bin_dir, "enhanced-dualsense-usb"),
         "--bluetooth-bin", os.path.join(bin_dir, "enhanced-dualsense-bluetooth"),
         "--config-dir", cfg_dir, "--resource-dir", res_dir],
        env=env, stdout=log, stderr=subprocess.STDOUT,
    )
    return {
        "tmp": tmp, "bin_dir": bin_dir, "res_dir": res_dir, "cfg_dir": cfg_dir,
        "run_dir": run_dir, "sock_path": sock_path, "disconnect_file": disconnect_file,
        "log_path": log_path, "log": log, "proc": proc,
        "bridge_sock": os.path.join(run_dir, "bridge.sock"),
    }


def session_log(s):
    s["log"].flush()
    with open(s["log_path"]) as f:
        return f.read()


def close_session(s, label):
    proc = s["proc"]
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=4)
        except subprocess.TimeoutExpired:
            proc.kill()
    s["log"].close()
    print("--- %s hub log (tail) ---" % label)
    with open(s["log_path"]) as f:
        lines = f.read().splitlines()
    for line in lines[-8:]:
        print("  " + line)
    shutil.rmtree(s["tmp"], ignore_errors=True)


def run_normal_session():
    s = prepare_session("eds-hub-test-")
    sock_path = s["sock_path"]
    bridge_sock = s["bridge_sock"]
    disconnect_file = s["disconnect_file"]
    cfg_dir = s["cfg_dir"]
    try:
        st = wait_for(sock_path, lambda x: x.get("kind") == "hub", timeout=6)
        check(bool(st and st.get("kind") == "hub"), "hub control socket answers (kind=hub)")
        check(st and st.get("controller", {}).get("present") is True, "hub reports simulated controller present (USB)")
        check(st and st.get("hub", {}).get("bridge_socket") == bridge_sock,
              "hub reports the bridge control socket path: %s" % (st or {}).get("hub", {}).get("bridge_socket"))
        check(socket_mode(s["run_dir"]) == 0o700, "hub runtime socket directory mode is 0700")
        check(socket_mode(sock_path) == 0o600, "hub control socket mode is 0600")

        st = wait_for(sock_path, lambda x: x.get("state") == "running")
        check(st and st.get("state") == "running", "hub spawns the USB bridge child; state=running (got %s)" % (st or {}).get("state"))
        br = (st or {}).get("bridge") or {}
        check(br.get("transport") == "USB" and br.get("controller", {}).get("connected") is True,
              "bridge status polled over private control socket; controller connected")
        check(st.get("transport") == "USB", "hub exposes transport=USB")
        check(os.path.exists(bridge_sock), "bridge control socket exists: " + bridge_sock)
        check(socket_mode(bridge_sock) == 0o600, "bridge control socket mode is 0600")

        override = {
            "haptics_master_enabled": True, "haptics_master_percent": 55,
            "haptics_surface_enabled": True, "haptics_surface_percent": 100,
            "haptics_impact_enabled": True, "haptics_impact_percent": 100,
            "l2_brake_enabled": True, "l2_brake_percent": 120,
            "abs_enabled": True, "abs_percent": 100,
            "r2_throttle_enabled": True, "r2_throttle_percent": 100,
            "r2_effects_enabled": True, "r2_effects_percent": 100,
            "lighting_enabled": False, "lighting_brightness_percent": 0,
        }
        resp = call(sock_path, "set_override", {"override": override})
        check(resp.get("ok") is True and resp.get("override_active") is True, "set_override accepted; hub override_active=true")
        override_path = os.path.join(cfg_dir, "gui_override.json")
        check(os.path.exists(override_path), "override persisted to config dir: " + override_path)
        st = wait_for(sock_path, lambda x: ((x.get("bridge") or {}).get("settings", {}).get("haptics", {}).get("master_percent") == 55))
        br = (st or {}).get("bridge") or {}
        eff = br.get("settings", {})
        check(eff.get("haptics", {}).get("master_percent") == 55, "bridge effective haptics master = 55 after override")
        check(eff.get("adaptive_triggers", {}).get("l2_brake_percent") == 120, "bridge effective L2 brake = 120 after override")
        check(eff.get("lighting", {}).get("enabled") is False, "bridge effective lighting disabled after override")
        check(br.get("override_active") is True, "bridge reports override_active")

        # Simulate controller unplug: fake bridge exits with code 10.
        open(disconnect_file, "w").close()
        st = wait_for(sock_path, lambda x: x.get("state") == "reconnecting", timeout=6)
        check(st and st.get("state") == "reconnecting", "controller disconnect -> state=reconnecting (got %s)" % (st or {}).get("state"))
        check(st and st.get("bridge") is None, "bridge status cleared while disconnected")
        detail = (st or {}).get("state_detail", "")
        check("disconnected" in detail.lower() or "reconnect" in detail.lower(), "state_detail explains reconnect: %r" % detail)
        check(not os.path.exists(bridge_sock), "stale bridge socket removed after bridge exit")

        # Simulate controller reconnect: hub must respawn the bridge and re-apply the override.
        os.remove(disconnect_file)
        st = wait_for(sock_path, lambda x: x.get("state") == "running", timeout=8)
        check(st and st.get("state") == "running", "controller reconnect -> hub respawns bridge; state=running")
        st = wait_for(sock_path, lambda x: ((x.get("bridge") or {}).get("settings", {}).get("haptics", {}).get("master_percent") == 55), timeout=5)
        br = (st or {}).get("bridge") or {}
        check(br.get("settings", {}).get("haptics", {}).get("master_percent") == 55, "override survives reconnect (master=55)")

        resp = call(sock_path, "clear_override")
        check(resp.get("ok") is True and resp.get("override_active") is False, "clear_override accepted; override_active=false")
        check(not os.path.exists(override_path), "override file removed")
        st = wait_for(sock_path, lambda x: ((x.get("bridge") or {}).get("settings", {}).get("haptics", {}).get("master_percent") == 100))
        br = (st or {}).get("bridge") or {}
        check(br.get("settings", {}).get("haptics", {}).get("master_percent") == 100 and br.get("override_active") is False,
              "bridge follows BeamNG settings again (master=100, override_active=false)")

        resp = call(sock_path, "stop")
        check(resp.get("ok") is True and resp.get("state") == "stopped", "stop -> state=stopped")
        time.sleep(0.6)
        st = call(sock_path, "status")
        check(st.get("state") == "stopped" and st.get("bridge") is None, "stopped hub keeps bridge stopped")
        check(not os.path.exists(bridge_sock), "stale bridge socket removed when the bridge stops")

        resp = call(sock_path, "start")
        check(resp.get("ok") is True and resp.get("state") != "stopped", "start accepted")
        st = wait_for(sock_path, lambda x: x.get("state") == "running", timeout=8)
        check(st and st.get("state") == "running", "start -> bridge running again")

        # Repeated restarts: every restart must stop the old bridge, remove its
        # socket, start a new bridge and bring it to running.
        for n in range(3):
            resp = call(sock_path, "restart")
            check(resp.get("ok") is True, "restart #%d accepted" % (n + 1))
            st = wait_for(sock_path, lambda x: x.get("state") == "running", timeout=8)
            check(st and st.get("state") == "running", "restart #%d -> bridge running" % (n + 1))
            check(os.path.exists(bridge_sock), "restart #%d -> bridge socket exists" % (n + 1))
            check(st.get("bridge") is not None, "restart #%d -> bridge answers status" % (n + 1))

        # Closing a GUI client (connection only) must not stop the hub or bridge.
        call(sock_path, "status")
        time.sleep(0.8)
        st = call(sock_path, "status")
        check(st.get("state") == "running" and st.get("bridge") is not None,
              "closing a GUI client does not stop the hub or the bridge")
        check(os.path.exists(bridge_sock), "bridge socket remains after the GUI client closes")

        resp = call(sock_path, "shutdown")
        check(resp.get("ok") is True, "shutdown accepted")
        try:
            s["proc"].wait(timeout=5)
        except subprocess.TimeoutExpired:
            pass
        check(s["proc"].poll() is not None, "hub process exits after shutdown")
        check(not os.path.exists(sock_path), "hub control socket removed on exit")
        check(not os.path.exists(bridge_sock), "bridge socket removed on hub shutdown")

        log_text = session_log(s)
        check("bridge command failed" not in log_text, "hub log has no 'bridge command failed' errors")
        check("hub control socket ready" in log_text, "hub log records hub control socket ready")
        check("bridge control socket ready after" in log_text, "hub log records when the bridge control socket became ready")
    finally:
        close_session(s, "normal")


def run_slow_start_session():
    s = prepare_session("eds-hub-slow-", start_delay="2.0")
    sock_path = s["sock_path"]
    bridge_sock = s["bridge_sock"]
    cfg_dir = s["cfg_dir"]
    try:
        # Leave a dead socket file at the bridge path before the hub starts.
        make_stale_socket(bridge_sock)
        check(os.path.exists(bridge_sock), "test setup: stale bridge socket exists before hub start")

        st = wait_for(sock_path, lambda x: x.get("kind") == "hub", timeout=6)
        check(bool(st and st.get("kind") == "hub"), "slow session: hub control socket answers")

        # Send an override while the bridge process exists but its socket is
        # still being created. This must not produce 'bridge command failed'.
        override = {
            "haptics_master_enabled": True, "haptics_master_percent": 55,
            "l2_brake_enabled": True, "l2_brake_percent": 120,
        }
        resp = call(sock_path, "set_override", {"override": override})
        check(resp.get("ok") is True, "slow session: set_override accepted during bridge startup")
        check(resp.get("state") == "starting",
              "slow session: bridge is still starting when the command is sent (state=%s)" % resp.get("state"))
        errs = resp.get("errors") or []
        check(not any("bridge command failed" in e for e in errs),
              "slow session: no bridge command failure while the socket is not ready")

        st = wait_for(sock_path, lambda x: x.get("state") == "running", timeout=12)
        check(st and st.get("state") == "running",
              "slow session: bridge reaches running after its socket becomes ready (got %s)" % (st or {}).get("state"))
        check(os.path.exists(bridge_sock), "slow session: bridge socket exists after startup")
        check(socket_mode(bridge_sock) == 0o600, "slow session: bridge socket mode is 0600")
        st = wait_for(sock_path, lambda x: ((x.get("bridge") or {}).get("settings", {}).get("haptics", {}).get("master_percent") == 55), timeout=5)
        br = (st or {}).get("bridge") or {}
        check(br.get("settings", {}).get("haptics", {}).get("master_percent") == 55,
              "slow session: override sent during startup is applied when the bridge is ready")
        check(br.get("settings", {}).get("adaptive_triggers", {}).get("l2_brake_percent") == 120,
              "slow session: L2 brake value sent during startup is applied")

        resp = call(sock_path, "stop")
        check(resp.get("ok") is True, "slow session: stop accepted")
        time.sleep(0.4)
        check(not os.path.exists(bridge_sock), "slow session: bridge socket removed on stop")

        resp = call(sock_path, "shutdown")
        check(resp.get("ok") is True, "slow session: shutdown accepted")
        try:
            s["proc"].wait(timeout=5)
        except subprocess.TimeoutExpired:
            pass
        check(s["proc"].poll() is not None, "slow session: hub process exits")

        log_text = session_log(s)
        check("removed stale bridge socket" in log_text, "slow session: hub removed the stale bridge socket")
        check("bridge control socket ready after" in log_text, "slow session: hub logged socket ready delay")
        check("queued until it is ready" in log_text, "slow session: hub logged the queued command")
        check("queued bridge command delivered" in log_text, "slow session: queued command was delivered after ready")
        check("bridge command failed" not in log_text,
              "slow session: hub log has no 'bridge command failed' errors")
    finally:
        close_session(s, "slow")


def main():
    if not os.path.exists(HUB):
        print("hub binary not found:", HUB)
        return 2
    run_normal_session()
    run_slow_start_session()
    print("HUB INTEGRATION %s: %d checks, %d failed" % ("PASS" if fails == 0 else "FAIL", checks, fails))
    return 0 if fails == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
