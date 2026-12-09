"""An offline LlamaIndex Workflow using the public event and step APIs."""
from workflows import Workflow, step
from workflows.events import StartEvent, StopEvent


class EchoWorkflow(Workflow):
    @step
    async def echo(self, ev: StartEvent) -> StopEvent:
        return StopEvent(result=ev.value)


async def run(value: str) -> str:
    return await EchoWorkflow(timeout=10).run(value=value)
