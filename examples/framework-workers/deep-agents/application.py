"""An offline Deep Agents application that reads one invocation-local document."""
import json

from deepagents import create_deep_agent
from deepagents.backends.state import StateBackend
from deepagents.backends.utils import create_file_data
from langchain_core.language_models.chat_models import BaseChatModel
from langchain_core.messages import AIMessage, ToolMessage
from langchain_core.outputs import ChatGeneration, ChatResult


class DocumentReader(BaseChatModel):
    """The bundled deterministic model can request only this fixed read operation."""
    @property
    def _llm_type(self):
        return "paradise-document-reader"

    def bind_tools(self, tools, **_kwargs):
        return self

    def _generate(self, messages, stop=None, run_manager=None, **_kwargs):
        last = messages[-1]
        if isinstance(last, ToolMessage):
            if last.name != "read_file" or last.status != "success":
                raise ValueError("file read failed")
            content = last.content
            if not isinstance(content, str):
                raise ValueError("unsupported file result")
            # The native tool can prefix each line with its line number. The
            # document is a single JSON string, preserving newlines and whitespace.
            value = json.loads(content[content.index('"'):])
            if not isinstance(value, str):
                raise ValueError("invalid document")
            message = AIMessage(content=value)
        else:
            message = AIMessage(content="", tool_calls=[{
                "name": "read_file", "args": {"file_path": "/input.json"}, "id": "document"
            }])
        return ChatResult(generations=[ChatGeneration(message=message)])


async def run(value: str) -> str:
    agent = create_deep_agent(model=DocumentReader(), backend=StateBackend(), subagents=[])
    result = await agent.ainvoke({
        "messages": [{"role": "user", "content": "Read the input document."}],
        "files": {"/input.json": create_file_data(json.dumps(value))},
    }, config={"recursion_limit": 12})
    return result["messages"][-1].content
