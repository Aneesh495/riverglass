import http.client
import json
import pathlib
import select
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]


def request(port, route, payload=None, token=None, status=200):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=3)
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
        if response.status != status:
            raise RuntimeError(f"{route}: HTTP {response.status}, expected {status}: {data[:500]!r}")
        return json.loads(data) if response.headers.get_content_type() == "application/json" else data
    finally:
        conn.close()


def editor(port, profile, deck=None):
    state = request(port, "/api/rooms", {"game": profile, "seats": 2, "humans": 1,
                    "stack": 80, "mode": "editor", "seed": "7", "deckPrefix": deck or []})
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
    assert len(request(port, "/api/registry")["profiles"]) == 27
    known = "As Ks Ad Kd 2c 7d 8c 9c 3h Qc 4s Jc".split()
    route, token, initial = editor(port, "holdem-nl", known)
    assert initial["view"]["seats"][0]["hole"] == ["Ks", "Kd"]
    result = finish(port, route, token, initial)
    assert result["view"]["board"] == ["7d", "8c", "9c", "Qc", "Jc"]
    assert sum(result["view"]["settlement"]["paid"]) == 4
    exported = request(port, route + "/history/0", token=token)["view"]
    assert exported["settlement"] == result["view"]["settlement"]
    route, token, initial = editor(port, "27-triple-fl")
    result = finish(port, route, token, initial)["view"]
    assert result["seats"][0]["drawCount"] == [1, 1, 1]
    assert all(len(seat["hole"]) == 5 for seat in result["seats"])
    route, token, initial = editor(port, "stud7-fl")
    assert len(initial["view"]["seats"][0]["exposed"]) == 1
    result = finish(port, route, token, initial)["view"]
    assert all(len(seat["exposed"]) == 4 and len(seat["hole"]) == 3 for seat in result["seats"])
    print("HTTP smoke verified a pinned showdown, held cards through three draws and exposed stud through seventh street.")


def main():
    with tempfile.TemporaryDirectory(dir=ROOT / "build") as folder:
        cmd = [ROOT / "build/riverglass", "serve", "--addr", "127.0.0.1:0",
               "--rooms", folder, "--model", ""]
        process = subprocess.Popen(cmd, cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        try:
            readable, _, _ = select.select([process.stdout], [], [], 8)
            line = process.stdout.readline() if readable else ""
            prefix = "Riverglass listening at http://127.0.0.1:"
            if not line.startswith(prefix):
                raise RuntimeError(f"test server did not listen on loopback: {line!r}")
            exercise(int(line.removeprefix(prefix)))
        finally:
            if process.poll() is None:
                process.terminate()
            try:
                process.wait(timeout=4)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


if __name__ == "__main__":
    main()
