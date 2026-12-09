"""One-turn Agents SDK Runner with owner-scoped previous session output."""
import os
from pathlib import Path

import httpx2
from agents import (
    Agent, ModelSettings, OpenAIChatCompletionsModel, RunConfig, Runner, SQLiteSession, set_tracing_disabled,
)
from openai import AsyncOpenAI
from pydantic import BaseModel, ConfigDict, Field

from model_gateway import gateway_url


set_tracing_disabled(True)


class Reply(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)
    value: str = Field(max_length=8192)


async def run_with_previous(value: str, previous: str | None) -> str:
    token = Path(os.environ["PARADISE_MODEL_TOKEN_FILE"]).read_text().strip()
    if not token:
        raise ValueError("project model credential missing")
    async with httpx2.AsyncClient(trust_env=False, follow_redirects=False, verify=os.environ.get("PARADISE_MODEL_CA") or True) as http:
        async with AsyncOpenAI(api_key=token, base_url=gateway_url(), http_client=http, max_retries=0, timeout=90) as provider:
            agent = Agent(
                name="paradise",
                instructions='Return only a JSON object with one string field named "value".',
                model=OpenAIChatCompletionsModel(os.environ["PARADISE_MODEL"], provider),
                model_settings=ModelSettings(max_tokens=128, temperature=0),
            )
            session = SQLiteSession("turn")
            try:
                if previous is not None:
                    await session.add_items([{"role": "assistant", "content": previous}])
                result = await Runner.run(agent, value, session=session, max_turns=1, run_config=RunConfig(tracing_disabled=True))
                return Reply.model_validate_json(result.final_output).value
            finally:
                session.close()
