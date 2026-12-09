"""A deterministic CrewAI Flow with no external model or tool dependency."""
from crewai.flow.flow import Flow, start
from pydantic import BaseModel


class EchoState(BaseModel):
    value: str = ""


class EchoFlow(Flow[EchoState]):
    @start()
    def echo(self) -> str:
        return self.state.value


async def run(value: str) -> str:
    return await EchoFlow().kickoff_async(inputs={"value": value})
