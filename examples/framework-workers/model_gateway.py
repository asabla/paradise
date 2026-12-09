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


async def text_completion(messages):
    """Send bounded text turns to the operator's authenticated project gateway."""
    from pathlib import Path
    import httpx2

    token = Path(os.environ["PARADISE_MODEL_TOKEN_FILE"]).read_text().strip()
    if not token:
        raise ValueError("project model credential missing")
    async with httpx2.AsyncClient(trust_env=False, follow_redirects=False, timeout=90,
                                  verify=os.environ.get("PARADISE_MODEL_CA") or True) as client:
        response = await client.post(gateway_url() + "/chat/completions",
            headers={"Authorization": "Bearer " + token},
            json={"model": os.environ["PARADISE_MODEL"], "max_tokens": 128, "temperature": 0,
                  "messages": [{"role": "system", "content": 'Return JSON with one string field named "value".'}, *messages]})
        response.raise_for_status()
        content = response.json()["choices"][0]["message"]["content"]
        if not isinstance(content, str):
            raise ValueError("expected a text completion")
        return content


def reply_value(text):
    import json
    reply = json.loads(text)
    if not isinstance(reply, dict) or set(reply) != {"value"} or not isinstance(reply["value"], str) or len(reply["value"]) > 8192:
        raise ValueError("invalid project model output")
    return reply["value"]
