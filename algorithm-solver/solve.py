"""Solve the current Cube-Unmix board through its local HTTP API."""

import argparse
import json
import math
import os
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

import kociemba


SOLVED = "".join(face * 9 for face in "URFDLB")


class CubeHTTPError(RuntimeError):
    def __init__(self, status, details):
        super().__init__(f"HTTP {status}: {details}")
        self.status = status
        try:
            payload = json.loads(details)
        except ValueError:
            payload = None
        self.state = payload.get("state") if isinstance(payload, dict) else None


def request(base_url, path, body=None):
    data = None if body is None else json.dumps(body).encode("utf-8")
    req = Request(
        base_url + path,
        data=data,
        headers={"Accept": "application/json", "Content-Type": "application/json"},
    )
    try:
        with urlopen(req, timeout=7) as response:
            return json.load(response)
    except HTTPError as error:
        details = error.read(8192).decode("utf-8", errors="replace")
        raise CubeHTTPError(error.code, details) from error
    except (URLError, TimeoutError) as error:
        raise RuntimeError(f"Connection to Cube-Unmix failed: {error}") from error


def solve_one(base_url, state, plan_only):
    if not state["ready"] or not state.get("facelets"):
        raise RuntimeError("Start free or timed play to get a playable cube.")

    initial = state["facelets"]
    notation = [] if initial == SOLVED else kociemba.solve(initial).split()
    print("解法:", " ".join(notation) or "すでに揃っています", flush=True)
    if plan_only:
        return state

    turns = 0
    for token in notation:
        move = token.removesuffix("2")
        for _ in range(2 if token.endswith("2") else 1):
            try:
                state = request(
                    base_url,
                    "/cube?wait=true",
                    {"move": move, "expected_revision": state["revision"]},
                )
            except CubeHTTPError as error:
                if error.status == 409 and error.state and error.state.get("screen") == "result":
                    return error.state
                raise
            if state["screen"] == "result":
                return state
            if state.get("move") != move:
                raise RuntimeError("The server did not confirm the move. Read the board before retrying.")
            turns += 1
    if state.get("facelets") != SOLVED:
        raise RuntimeError("The final board is not solved. Read the board before retrying.")
    print(f"成功: 90°回転 {turns} 回", flush=True)
    return state


def solve(base_url, plan_only, wait=1.0):
    state = request(base_url, "/cube?wait=true")
    if state["screen"] == "title" and not plan_only:
        state = request(base_url, "/scene?wait=true", {"action": "free"})
    if plan_only or state["mode"] != "timed":
        result = solve_one(base_url, state, plan_only)
        if not plan_only and result["mode"] == "time_attack" and result.get("success"):
            print(f"クリアタイム: {result['elapsed_ms'] / 1000:.3f} 秒")
        return

    while state["screen"] != "result":
        if state["screen"] != "game" or state["mode"] != "timed":
            raise RuntimeError("The timed run was interrupted.")
        state = solve_one(base_url, state, plan_only=False)
        if state["screen"] != "result":
            state = request(base_url, "/cube?wait=true")
            if state["screen"] == "game" and state["mode"] == "timed" and state["ready"] and wait > 0:
                delay = min(wait, state["remaining_ms"] / 1000)
                time.sleep(delay)
                state = request(base_url, "/cube?wait=true")
    print(f"時間終了: {state['count']} 個解けました")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    port = os.environ.get("CUBE_UNMIX_PORT", "38473")
    parser.add_argument("--url", default=f"http://127.0.0.1:{port}", help="Cube-Unmix HTTP base URL")
    parser.add_argument("--plan-only", action="store_true", help="Print the solution without playing moves")
    parser.add_argument("--wait", type=float, default=1.0, metavar="SECONDS",
                        help="Pause after each new timed puzzle becomes playable (default: 1 second)")
    args = parser.parse_args()
    if not math.isfinite(args.wait) or args.wait < 0:
        parser.error("--wait must be a finite, nonnegative number of seconds")
    try:
        solve(args.url.rstrip("/"), args.plan_only, args.wait)
    except (RuntimeError, ValueError, KeyError) as error:
        print(error, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
