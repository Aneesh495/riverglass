import contextlib
import http.client
import json
import os
import pathlib
import select
import subprocess
import tempfile
import time

ROOT = pathlib.Path(__file__).resolve().parents[1]


def request(port, route, payload=None, token=None, status=200, timeout=3):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=timeout)
    try:
        headers = {}
        if token:
            headers["Authorization"] = "Bearer " + token
        body = None
        if payload is not None:
            headers["Content-Type"] = "application/json"
            body = json.dumps(payload)
        conn.request("GET" if body is None else "POST", route, body, headers)
        response = conn.getresponse()
        data = response.read()
        if response.status not in ((status,) if isinstance(status, int) else status):
            raise RuntimeError(f"{route}: HTTP {response.status}, expected {status}: {data[:500]!r}")
        return json.loads(data) if response.headers.get_content_type() == "application/json" else data
    finally:
        conn.close()


def open_table(port, profile, deck=None, mode="editor", stack=80):
    state = request(port, "/api/rooms", {"game": profile, "seats": 2, "humans": 1,
                    "stack": stack, "mode": mode, "seed": "7" if mode == "editor" else "0", "deckPrefix": deck or []})
    token = state["invites"][0]["token"]
    route = "/api/rooms/" + state["id"]
    request(port, route, status=404)
    return route, token, state


def finish(port, route, token, state):
    for _ in range(45):
        view = state["view"]
        if view["phase"] == "complete":
            return state
        moves = view["legal"]["moves"]
        if "discard" in moves:
            action = {"move": "discard", "indices": [0]}
        else:
            action = {"move": "check" if "check" in moves else "call"}
        state = request(port, route, {"version": state["version"], "command": "act",
                        "action": action}, token)
    raise RuntimeError("manual hand did not reach settlement")


def exercise(port):
    page = request(port, "/")
    assert b"Riverglass" in page and b"deckPrefix" in page
    registry = request(port, "/api/registry")
    assert len(registry["profiles"]) == 27 and len(registry["rotations"]) == 3
    known = "As Ks Ad Kd 2c 7d 8c 9c 3h Qc 4s Jc".split()
    route, token, initial = open_table(port, "holdem-nl", known)
    assert initial["view"]["seats"][0]["hole"] == ["Ks", "Kd"]
    result = finish(port, route, token, initial)
    assert result["view"]["board"] == ["7d", "8c", "9c", "Qc", "Jc"]
    assert sum(result["view"]["settlement"]["paid"]) == 4
    exported = request(port, route + "/history/0", token=token)["view"]
    assert exported["settlement"] == result["view"]["settlement"]
    route, token, initial = open_table(port, "27-triple-fl")
    result = finish(port, route, token, initial)["view"]
    assert result["seats"][0]["drawCount"] == [1, 1, 1]
    assert all(len(seat["hole"]) == 5 for seat in result["seats"])
    route, token, initial = open_table(port, "stud7-fl")
    assert len(initial["view"]["seats"][0]["exposed"]) == 1
    result = finish(port, route, token, initial)["view"]
    assert all(len(seat["exposed"]) == 4 and len(seat["hole"]) == 3 for seat in result["seats"])
    print("HTTP smoke verified a pinned showdown, held cards through three draws and exposed stud through seventh street.")

    for profile in registry["profiles"]:
        for mode in ("editor", "play"):
            route, token, opened = open_table(port, profile["id"], mode=mode)
            if mode == "editor":
                options = {"samples": 32, "seed": "702", "style": "check-call"}
                live = request(port, route + "/ev", options, token)
                branch = request(port, "/api/replay/ev", {"replay": opened["editorRecord"],
                                 "prefix": 0, "options": options})
                assert live["actions"] and live == branch
            complete = finish(port, route, token, opened)
            assert complete["view"]["profile"]["id"] == profile["id"]
            assert sum(s["stack"] for s in complete["view"]["seats"]) == 160
            if mode == "play":
                assert ("/" + profile["id"] + " ") in complete["botPolicy"]
                assert any(e["kind"] == "action" and e["seat"] == 1 for e in complete["view"]["events"])
            exported = request(port, route + "/history/0", token=token)
            assert exported["view"]["settlement"] == complete["view"]["settlement"]
    total = 0
    for rotation in registry["rotations"]:
        route, token, state = open_table(port, rotation["id"], stack=1000)
        preset = [leg for leg in rotation["legs"] for _ in range(rotation["handsPerLeg"])]
        for number, profile in enumerate(preset):
            assert state["view"]["profile"]["id"] == profile and state["view"]["button"] == number % 2
            if number:
                assert [s["stack"] + s["committed"] for s in state["view"]["seats"]] == stacks
            state = finish(port, route, token, state)
            assert state["handNumber"] == number
            stacks = [s["stack"] for s in state["view"]["seats"]]
            assert sum(stacks) == 2000
            total += 1
            if number + 1 < len(preset):
                state = request(port, route, {"version": state["version"], "command": "next", "action": {}}, token)
    print(f"HTTP checked all 27 profiles in both modes, action EV at each editor start, and {total} hands through the three live rotations.")


def exercise_clock(port):
    opened = request(port, "/api/rooms", {"game": "holdem-nl", "seats": 2, "humans": 2,
                    "stack": 80, "mode": "play", "turnSeconds": 5})
    route = "/api/rooms/" + opened["id"]
    token = opened["invites"][0]["token"]
    assert opened["clock"]["remainingMillis"] > 0
    deadline = time.monotonic() + 8
    while time.monotonic() < deadline:
        current = request(port, route, token=token)
        if current["version"] != opened["version"]:
            assert current["view"]["phase"] == "complete"
            assert current["lastTimeout"] == {"seat": 0, "action": "fold"}
            print("HTTP clock expired without a player action and committed the timeout fold.")
            return
        time.sleep(0.1)
    raise RuntimeError("timed table did not advance before the deadline")


@contextlib.contextmanager
def server(engine, rooms, model="", web="web/dist"):
    cmd = [engine, "serve", "--addr", "127.0.0.1:0",
           "--rooms", rooms, "--model", model, "--web", web]
    with subprocess.Popen(cmd, cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True) as process:
        try:
            deadline = time.monotonic() + 8
            banner = bytearray()
            while b"\n" not in banner and len(banner) < 128:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    break
                readable, _, _ = select.select([process.stdout], [], [], remaining)
                if not readable:
                    break
                chunk = os.read(process.stdout.fileno(), 128 - len(banner))
                if not chunk:
                    break
                banner.extend(chunk)
            line, newline, _ = banner.partition(b"\n")
            prefix = b"Riverglass listening at http://127.0.0.1:"
            port = line.removeprefix(prefix)
            if not newline or not line.startswith(prefix) or not port.isdigit() or not 0 < int(port) < 65536:
                raise RuntimeError(f"test server did not listen on loopback: {bytes(line)!r}")
            yield int(port)
        finally:
            if process.poll() is None:
                process.terminate()
            try:
                process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


def main():
    with tempfile.TemporaryDirectory(dir=ROOT / "build") as folder:
        engine = ROOT / "build/riverglass"
        model = pathlib.Path(folder) / "smoke-model.json"
        rooms = pathlib.Path(folder) / "rooms"
        subprocess.run([engine, "train", "--hands", "50", "--seed", "391", "--out", model],
                       cwd=ROOT, timeout=15, check=True)
        with server(engine, rooms, model) as port:
            exercise(port)
            exercise_clock(port)


if __name__ == "__main__":
    main()
