"""Google ADK runner with a project-scoped model and an invocation-local ADK session."""
import os
from uuid import uuid4

from google.adk.agents import Agent
from google.adk.events import Event
from google.adk.models.base_llm import BaseLlm
from google.adk.models.llm_response import LlmResponse
from google.adk.runners import InMemoryRunner
from google.genai import types
from model_gateway import reply_value, text_completion


class ProjectModel(BaseLlm):
    async def generate_content_async(self, llm_request, stream=False):
        messages = []
        for item in llm_request.contents:
            if item.role not in ("model", "user") or not item.parts or any(part.text is None for part in item.parts):
                raise ValueError("only text turns are supported")
            messages.append({"role": "assistant" if item.role == "model" else "user",
                             "content": "".join(part.text for part in item.parts)})
        text = await text_completion(messages)
        yield LlmResponse(content=types.Content(role="model", parts=[types.Part(text=text)]))


async def run_with_previous(value: str, previous: str | None) -> str:
    agent = Agent(name="document_agent", model=ProjectModel(model=os.environ["PARADISE_MODEL"]))
    async with InMemoryRunner(agent=agent, app_name="paradise") as runner:
        session = await runner.session_service.create_session(app_name="paradise", user_id="owner")
        if previous is not None:
            await runner.session_service.append_event(session, Event(author=agent.name, invocation_id=uuid4().hex,
                content=types.Content(role="model", parts=[types.Part(text=previous)])))
        message = types.Content(role="user", parts=[types.Part(text=value)])
        output = None
        async for event in runner.run_async(user_id="owner", session_id=session.id, new_message=message):
            if event.is_final_response() and event.content and event.content.parts:
                output = reply_value("".join(p.text or "" for p in event.content.parts))
        if output is not None:
            return output
    raise ValueError("ADK returned no final response")
