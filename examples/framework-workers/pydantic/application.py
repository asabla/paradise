"""Pydantic AI code-first agent using the project model gateway."""
import os
from pathlib import Path
from model_gateway import gateway_url

import httpx2
from pydantic import BaseModel, ConfigDict, Field
from pydantic_ai import Agent, TextOutput
from pydantic_ai.messages import ModelResponse, TextPart, UserPromptPart
from pydantic_ai.models.function import FunctionModel


class Reply(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    value: str = Field(max_length=8192)


async def complete(messages, _info):
    parts = [part.content for message in messages for part in message.parts if isinstance(part, UserPromptPart)]
    if len(parts) != 1 or not isinstance(parts[0], str):
        raise ValueError("expected one text input")
    token = Path(os.environ["PARADISE_MODEL_TOKEN_FILE"]).read_text().strip()
    if not token:
        raise ValueError("model gateway credential missing")
    async with httpx2.AsyncClient(trust_env=False, timeout=90, verify=os.environ.get("PARADISE_MODEL_CA") or True) as client:
        response = await client.post(gateway_url() + "/chat/completions", headers={"Authorization": "Bearer " + token}, json={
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
