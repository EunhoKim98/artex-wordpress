#!/usr/bin/env python3
"""Run inside the ARTEX panel: verify its real runner/worker/proxy path."""

import base64
import json
import os
import secrets
import sys
import urllib.error
import urllib.parse
import urllib.request


def main():
    scope = json.loads(base64.b64decode(sys.argv[1], validate=True))
    target = scope["target_url"].rstrip("/")
    parsed = urllib.parse.urlsplit(target)
    if parsed.scheme != "http" or parsed.hostname != "host.docker.internal":
        raise RuntimeError("Unexpected local lab endpoint")

    direct = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with direct.open(target + "/wp-json/", timeout=20) as response:
        document = json.load(response)
        if response.status != 200 or document.get("url", "").rstrip("/") != target:
            raise RuntimeError("WordPress REST URL does not match the Docker endpoint")

    runner = os.environ.get("ARTEX_RUNNER_URL", "http://artex-runner:8789").rstrip("/")
    token = os.environ.get("ARTEX_RUNNER_TOKEN", "")
    if not token:
        raise RuntimeError("The panel has no configured runner token")

    def request(path, payload=None, method=None):
        data = None if payload is None else json.dumps(payload).encode()
        req = urllib.request.Request(
            runner + path,
            data=data,
            method=method or ("POST" if data is not None else "GET"),
            headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
        )
        with direct.open(req, timeout=90) as response:
            return json.load(response)

    health = request("/v1/health")
    if not health.get("ok") or not health.get("docker"):
        raise RuntimeError("ARTEX runner or Docker is not ready")

    # A fresh disposable worker is tested through its configured HTTP proxy.
    # No model call or scan is started, and no application task is changed.
    task = "wplab-verify-" + secrets.token_hex(6)
    worker_code = r'''
import json, os, urllib.error, urllib.request
proxy = os.environ.get('HTTP_PROXY') or os.environ.get('http_proxy')
if not proxy:
    raise RuntimeError('The task worker has no egress proxy')
os.environ['NO_PROXY'] = ''
os.environ['no_proxy'] = ''
client = urllib.request.build_opener(urllib.request.ProxyHandler({'http': proxy, 'https': proxy}))
with client.open(TARGET + '/wp-json/', timeout=20) as response:
    data = json.load(response)
    if response.status != 200 or data.get('url', '').rstrip('/') != TARGET:
        raise RuntimeError('Unexpected WordPress response or redirect')
try:
    client.open('http://host.docker.internal:8787/api/health', timeout=10)
except urllib.error.HTTPError as error:
    if error.code != 403:
        raise RuntimeError('Unexpected control-port refusal') from None
else:
    raise RuntimeError('The lab scope unexpectedly permits the ARTEX control port')
print('wordpress_rest_ok; unrelated_control_port_denied')
'''
    worker_code = "TARGET = " + repr(target) + "\n" + worker_code
    try:
        result = request(
            "/v1/tasks/" + task + "/exec",
            {
                "argv": ["python3", "-c", worker_code],
                "timeout_ms": 45000,
                "scope_domains": scope["scope_domains"],
                "scope_cidrs": scope["scope_cidrs"],
            },
        )
        if result.get("exit_code") != 0 or result.get("timed_out"):
            # Do not echo worker output or infrastructure credentials.
            raise RuntimeError("The scoped task-worker network probe failed")
        if "wordpress_rest_ok; unrelated_control_port_denied" not in result.get("stdout", ""):
            raise RuntimeError("The worker did not confirm the expected result")
    finally:
        request("/v1/tasks/" + task, method="DELETE")

    print(json.dumps({
        "ok": True,
        "target_url": target,
        "checks": ["panel_to_wordpress", "panel_to_runner", "worker_via_egress_proxy_to_wordpress", "unrelated_control_port_denied"],
        "temporary_worker_removed": True,
    }))


try:
    main()
except urllib.error.HTTPError as error:
    print("Network verification failed: HTTP " + str(error.code), file=sys.stderr)
    sys.exit(1)
except Exception as error:
    # urllib exceptions and runner bodies may contain network credentials.
    print("Network verification failed (" + type(error).__name__ + "). Check lab and runner health.", file=sys.stderr)
    sys.exit(1)
