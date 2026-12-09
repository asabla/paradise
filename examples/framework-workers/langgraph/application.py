"""A branching LangGraph workflow whose native interrupt requires a host decision."""
from uuid import uuid4
from typing import TypedDict

from langgraph.checkpoint.memory import InMemorySaver
from langgraph.graph import END, START, StateGraph
from langgraph.types import Command, interrupt


class State(TypedDict, total=False):
    value: str
    review: bool
    approved: bool
    result: str
    turns: int


def workflow(saver):
    def review(_state):
        return {"approved": interrupt("review") is True}

    def finish(state):
        if state["review"] and not state.get("approved"):
            raise ValueError("review denied")
        return {"result": state["value"], "turns": state.get("turns", 0) + 1}

    graph = StateGraph(State)
    graph.add_node("review_input", review)
    graph.add_node("finish", finish)
    graph.add_conditional_edges(START, lambda s: "review_input" if s["review"] else "finish",
                                ["review_input", "finish"])
    graph.add_edge("review_input", "finish")
    graph.add_edge("finish", END)
    return graph.compile(checkpointer=saver)


async def run_checkpointed(value, previous, requires_review, approve):
    graph = workflow(InMemorySaver())
    config = {"configurable": {"thread_id": str(uuid4())}}
    prior_value = None
    if previous is not None:
        # v0 workers returned only the completed value. Import one completed
        # turn when resuming such a checkpoint for the first time.
        prior_value = previous["value"]
        saved = previous.get("graph", {"version": 1, "turns": 1, "result": prior_value})
        if (saved.get("version") != 1 or type(saved.get("turns")) is not int
                or not 1 <= saved["turns"] < 2**53
                or not isinstance(prior_value, str) or saved.get("result") != prior_value):
            raise ValueError("invalid completed graph checkpoint")
        # Only declared application channels are restored. Approval and
        # scheduler state are local to the invocation that obtained them.
        await graph.aupdate_state(config, {"result": prior_value, "turns": saved["turns"]}, as_node="finish")
    request = {"value": value, "review": requires_review, "approved": False}
    async for update in graph.astream(request, config, stream_mode="updates"):
        if update.get("__interrupt__"):
            await approve()
            break
    else:
        return await completed(graph, config, prior_value)
    await graph.ainvoke(Command(resume=True), config)
    return await completed(graph, config, prior_value)


async def completed(graph, config, previous):
    snapshot = await graph.aget_state(config)
    if snapshot.next or snapshot.interrupts:
        raise ValueError("graph has unfinished work")
    state = snapshot.values
    output = {"value": state["result"], "graph": {"version": 1, "turns": state["turns"], "result": state["result"]}}
    if previous is not None:
        output["previous"] = previous
    return output
