"""Microsoft Agent Framework agent with a text-only project-scoped chat client."""
from agent_framework import Agent, BaseChatClient, ChatResponse, Message
from model_gateway import reply_value, text_completion


class ProjectModel(BaseChatClient):
    async def _inner_get_response(self, *, messages, stream, options, **kwargs):
        if stream:
            raise ValueError("this project gateway accepts a single bounded completion")
        turns = []
        for message in messages:
            if message.role not in ("user", "assistant"):
                raise ValueError("only user and assistant text turns are supported")
            turns.append({"role": message.role, "content": message.text})
        text = await text_completion(turns)
        return ChatResponse(messages=[Message("assistant", [text])])


async def run_with_previous(value: str, previous: str | None) -> str:
    agent = Agent(client=ProjectModel(), name="document_agent")
    messages = []
    if previous is not None:
        messages.append(Message("assistant", [previous]))
    messages.append(Message("user", [value]))
    result = await agent.run(messages)
    return reply_value(result.text)
