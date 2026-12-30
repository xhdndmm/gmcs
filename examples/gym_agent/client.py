"""Gymnasium-style HTTP client example for gmcs headless Agent API.

Usage:
    env = GmcsEnv("http://127.0.0.1:25587", agent_id="bot-1")
    obs, info = env.reset()
    obs, reward, terminated, truncated, info = env.step({"type": "move", "dx": 1.0, "step_ticks": 1})
"""

from __future__ import annotations

import json
import urllib.request
from typing import Any


class GmcsEnv:
    """Minimal zero-dependency Gymnasium-compatible wrapper around gmcs Agent HTTP API."""

    def __init__(
        self,
        base_url: str,
        agent_id: str = "agent-0",
        spawn_pos: tuple[float, float, float] = (0.5, 80.0, 0.5),
        observe_radius: int = 2,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.agent_id = agent_id
        self.spawn_pos = spawn_pos
        self.observe_radius = observe_radius
        self._base_snapshot_id: str | None = None

    def _request(self, method: str, path: str, payload: dict[str, Any] | None = None) -> dict[str, Any]:
        data = json.dumps(payload).encode("utf-8") if payload is not None else None
        req = urllib.request.Request(
            f"{self.base_url}{path}",
            data=data,
            method=method,
            headers={"Content-Type": "application/json"} if data is not None else {},
        )
        with urllib.request.urlopen(req, timeout=10) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def reset(self) -> tuple[dict[str, Any], dict[str, Any]]:
        if self._base_snapshot_id is None:
            snap = self._request("POST", "/v1/world/snapshot", {})
            self._base_snapshot_id = snap["snapshot_id"]
        else:
            self._request("POST", "/v1/world/restore", {"snapshot_id": self._base_snapshot_id})
        x, y, z = self.spawn_pos
        self._request("POST", "/v1/agents", {"id": self.agent_id, "x": x, "y": y, "z": z})
        obs = self._request("GET", f"/v1/agents/{self.agent_id}/observe?radius={self.observe_radius}")
        return obs, {"snapshot_id": self._base_snapshot_id}

    def step(self, action: dict[str, Any]) -> tuple[dict[str, Any], float, bool, bool, dict[str, Any]]:
        body = dict(action)
        body.setdefault("step_ticks", 1)
        body.setdefault("observe_radius", self.observe_radius)
        res = self._request("POST", f"/v1/agents/{self.agent_id}/step", body)
        obs = res["observation"]
        reward = 1.0 if res.get("success") else -0.1
        terminated = obs.get("health", 20.0) <= 0.0
        return obs, reward, terminated, False, {"stepped_ticks": res.get("stepped_ticks", 0)}
