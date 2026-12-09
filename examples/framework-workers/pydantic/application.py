"""Pydantic AI code-first agent using the project model gateway."""
import ipaddress
import os
import re
from pathlib import Path
from urllib.parse import urlsplit

import httpx2
from pydantic import BaseModel, ConfigDict, Field
from pydantic_ai import Agent, TextOutput
from pydantic_ai.messages import ModelResponse, TextPart, UserPromptPart
from pydantic_ai.models.function import FunctionModel


class Reply(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    value: str = Field(max_length=8192)


def endpoint():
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
    return raw + "/chat/completions"


async def complete(messages, _info):
    parts = [part.content for message in messages for part in message.parts if isinstance(part, UserPromptPart)]
    if len(parts) != 1 or not isinstance(parts[0], str):
        raise ValueError("expected one text input")
    token = Path(os.environ["PARADISE_MODEL_TOKEN_FILE"]).read_text().strip()
    if not token:
        raise ValueError("model gateway credential missing")
    async with httpx2.AsyncClient(trust_env=False, timeout=90, verify=os.environ.get("PARADISE_MODEL_CA") or True) as client:
        response = await client.post(endpoint(), headers={"Authorization": "Bearer " + token}, json={
            "model": os.environ["PARADISE_MODEL"], "max_tokens": 128, "temperature": 0,
            "messages": [{"role": "system", "content": 'Return only a JSON object with one string field named "value".'},
                         {"role": "user", "content": parts[0]}],
        })
        response.raise_for_status()
        content = response.json()["choices"][0]["message"]["content"]
    if not isinstance(content, str):
        raise ValueError("expected a text completion")
    return ModelResponse(parts=[TextPart(content)])


def parse_reply(text: str) -> Reply:
    return Reply.model_validate_json(text)


agent = Agent(FunctionModel(complete), output_type=TextOutput(parse_reply), retries=0)


async def run(value: str) -> str:
    return (await agent.run(value)).output.value
