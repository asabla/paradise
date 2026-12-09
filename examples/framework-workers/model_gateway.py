"""Operator-configured project gateway for code-first Python workers."""
import ipaddress
import os
import re
from urllib.parse import urlsplit


def gateway_url():
    raw = os.environ["PARADISE_MODEL_GATEWAY"]
    url = urlsplit(raw)
    try:
        loopback = ipaddress.ip_address(url.hostname or "").is_loopback
    except ValueError:
        loopback = False
    service = re.fullmatch(r"[a-z0-9-]+\.[a-z0-9-]+\.svc", url.hostname or "")
    if (url.username is not None or url.password is not None or url.query or url.fragment
            or not re.fullmatch(r"/v1/projects/[a-z0-9-]+/model/v1", url.path)
            or not (loopback and url.scheme in ("http", "https") or service and url.scheme == "https")):
        raise ValueError("expected an explicit project gateway on loopback or a TLS cluster service")
    return raw
