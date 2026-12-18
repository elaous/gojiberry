#!/usr/bin/env python3
"""Make tamper variants, discovery routes and fixtures.json for sealed fixtures.

usage: tamper.py OUT SHA SHA2 PORT [BIG_SHA BIG_NAME]
"""
import hashlib
import json
import os
import shutil
import sys

out, sha, sha2, port = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
big = sys.argv[5:7]
base = f"http://127.0.0.1:{port}"
store = os.path.join(out, "store")
src = os.path.join(store, sha)


def read(p):
    with open(p, "rb") as f:
        return f.read()


def write(p, data):
    if os.path.exists(p):
        os.chmod(p, 0o644)
    with open(p, "wb") as f:
        f.write(data)


def flip(data, at=None):
    at = len(data) // 2 if at is None else at
    return data[:at] + bytes([data[at] ^ 1]) + data[at + 1:]


def flip_imprint(tsr, bundle):
    digest = hashlib.sha256(read(os.path.join(bundle, "manifest.sig"))).digest()
    at = tsr.index(digest)
    return flip(tsr, at + 3)


def other_pub():
    return read(os.path.join(out, "key2.pub.pem"))


def manifest_field(data):
    return data.replace(b'"tool_version": "', b'"tool_version": "X', 1)


VIDEO = "clip.mp4"
# name, file, transform(data, bundle_dir) or None to delete, expected failing check ("" = any failure)
VARIANTS = [
    ("video-flip-middle", VIDEO, lambda d, b: flip(d), "video"),
    ("video-flip-first", VIDEO, lambda d, b: flip(d, 0), "video"),
    ("video-flip-last", VIDEO, lambda d, b: flip(d, len(d) - 1), "video"),
    ("video-truncate", VIDEO, lambda d, b: d[: len(d) - 100], "video"),
    ("video-extend", VIDEO, lambda d, b: d + b"abc", "video"),
    ("video-missing", VIDEO, None, "video"),
    ("manifest-field", "manifest.json", lambda d, b: manifest_field(d), "signature"),
    ("manifest-flip", "manifest.json", lambda d, b: flip(d), ""),
    ("manifest-garbage", "manifest.json", lambda d, b: b"<html>nope</html>", "manifest"),
    ("manifest-missing", "manifest.json", None, "manifest"),
    ("sig-flip", "manifest.sig", lambda d, b: flip(d, 5), "signature"),
    ("sig-truncate", "manifest.sig", lambda d, b: d[:30], "signature"),
    ("sig-missing", "manifest.sig", None, "signature"),
    ("chunks-flip", "chunks.bin", lambda d, b: flip(d, 40), "chunks"),
    ("chunks-truncate", "chunks.bin", lambda d, b: d[:32], "chunks"),
    ("chunks-missing", "chunks.bin", None, "chunks"),
    ("tsr-imprint-flip", "manifest.tsr", lambda d, b: flip_imprint(d, b), "timestamp"),
    ("tsr-truncate", "manifest.tsr", lambda d, b: d[: len(d) // 2], "timestamp"),
    ("tsr-missing", "manifest.tsr", None, "timestamp"),
    ("pubkey-other", "signer.pub.pem", lambda d, b: other_pub(), "signature"),
    ("pubkey-garbage", "signer.pub.pem", lambda d, b: b"nope", "signature"),
    ("pubkey-missing", "signer.pub.pem", None, "signature"),
]

def localize_sidecar(dest):
    path = os.path.join(dest, VIDEO + ".evidence.json")
    doc = json.loads(read(path))
    for key, value in doc.items():
        if key != "evidence-version":
            doc[key] = value.rsplit("/", 1)[1]
    write(path, json.dumps(doc, indent=2).encode())


variants = []
for name, fname, fn, check in VARIANTS:
    dest = os.path.join(out, "t", name, sha)
    shutil.copytree(src, dest, ignore=shutil.ignore_patterns(".*"))
    for f in os.listdir(dest):
        os.chmod(os.path.join(dest, f), 0o644)
    localize_sidecar(dest)
    target = os.path.join(dest, fname)
    if fn is None:
        os.remove(target)
    else:
        write(target, fn(read(target), src))
    variants.append({"name": name, "file": fname, "url": f"/t/{name}/{sha}/{VIDEO}", "expect": "fail", "check": check})

# receipt.json is not an input of verification: tampering it must not change the result.
name = "receipt-flip"
dest = os.path.join(out, "t", name, sha)
shutil.copytree(src, dest, ignore=shutil.ignore_patterns(".*"))
for f in os.listdir(dest):
    os.chmod(os.path.join(dest, f), 0o644)
localize_sidecar(dest)
write(os.path.join(dest, "receipt.json"), flip(read(os.path.join(dest, "receipt.json"))))
variants.append({"name": name, "file": "receipt.json", "url": f"/t/{name}/{sha}/{VIDEO}", "expect": "pass", "check": ""})

# sidecar tamper: only the sidecar can lead to the bundle (no sibling manifest, no headers).
for name, fn in [("sidecar-flip", lambda d: flip(d, len(d) // 2)), ("sidecar-garbage", lambda d: b"[]"), ("sidecar-missing", None)]:
    dest = os.path.join(out, "t", name, sha)
    os.makedirs(dest)
    shutil.copy(os.path.join(src, VIDEO), os.path.join(dest, VIDEO))
    side = read(os.path.join(src, VIDEO + ".evidence.json"))
    if fn is not None:
        write(os.path.join(dest, VIDEO + ".evidence.json"), fn(side))
    variants.append({"name": name, "file": VIDEO + ".evidence.json", "url": f"/t/{name}/{sha}/{VIDEO}", "expect": "fail", "check": "" if name == "sidecar-flip" else "discovery"})

# discovery routes
routes = {}
rel = lambda *p: "/".join(p)
routes["/alias/clip.mp4"] = {"file": rel("store", sha, VIDEO), "headers": {}}
routes["/alias/clip.mp4.evidence.json"] = {"file": rel("store", sha, VIDEO + ".evidence.json"), "headers": {"Content-Type": "application/json"}}
routes["/bare/clip.mp4"] = {"file": rel("store", sha, VIDEO), "headers": {}}


def pointers(s, b=base):
    d = f"{b}/store/{s}/"
    return {"evidence-manifest": d + "manifest.json", "evidence-signature": d + "manifest.sig", "evidence-timestamp": d + "manifest.tsr",
            "evidence-pubkey": d + "signer.pub.pem", "evidence-chunks": d + "chunks.bin", "evidence-version": "1"}


wrong = pointers(sha2)
routes["/wrong-header/clip.mp4"] = {"file": rel("store", sha, VIDEO), "headers": {"x-amz-meta-" + k: v for k, v in wrong.items()}}
os.makedirs(os.path.join(out, "wrong"), exist_ok=True)
write(os.path.join(out, "wrong", "sidecar.json"), json.dumps(wrong, indent=2).encode())
routes["/wrong-sidecar/clip.mp4"] = {"file": rel("store", sha, VIDEO), "headers": {}}
routes["/wrong-sidecar/clip.mp4.evidence.json"] = {"file": "wrong/sidecar.json", "headers": {"Content-Type": "application/json"}}
write(os.path.join(out, "routes.json"), json.dumps(routes, indent=2).encode())

discovery = [
    {"name": "metadata-headers", "url": f"/store/{sha}/{VIDEO}", "method": "metadata-headers"},
    {"name": "sibling-manifest", "url": f"/nometa/{sha}/{VIDEO}", "method": "sibling-manifest"},
    {"name": "sidecar", "url": f"/alias/{VIDEO}", "method": "sidecar"},
    {"name": "bundle-folder", "url": f"/nometa/{sha}/", "method": "bundle-folder"},
    {"name": "manual", "url": f"/bare/{VIDEO}", "method": "manual",
     "manual": {k.removeprefix("evidence-"): v for k, v in pointers(sha).items() if k != "evidence-version"}},
]
wrong_pointer = [
    {"name": "wrong-header", "url": f"/wrong-header/{VIDEO}", "method": "metadata-headers"},
    {"name": "wrong-sidecar", "url": f"/wrong-sidecar/{VIDEO}", "method": "sidecar"},
]
fx = {"base": base, "sha": sha, "sha2": sha2, "file": VIDEO,
      "fingerprint": hashlib.sha256(__import__("base64").b64decode("".join(read(os.path.join(out, "key.pub.pem")).decode().splitlines()[1:-1]))[-32:]).hexdigest(),
      "discovery": discovery, "wrong_pointer": wrong_pointer, "variants": variants}
if big:
    fx["big"] = {"url": f"/store/{big[0]}/{big[1]}", "size": os.path.getsize(os.path.join(out, big[1]))}
write(os.path.join(out, "fixtures.json"), json.dumps(fx, indent=2).encode())
