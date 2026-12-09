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


def workflow(saver):
    def review(_state):
        return {"approved": interrupt("review") is True}

    def finish(state):
        if state["review"] and not state.get("approved"):
            raise ValueError("review denied")
        return {"result": state["value"]}

    graph = StateGraph(State)
    graph.add_node("review_input", review)
    graph.add_node("finish", finish)
    graph.add_conditional_edges(START, lambda s: "review_input" if s["review"] else "finish",
                                ["review_input", "finish"])
    graph.add_edge("review_input", "finish")
    graph.add_edge("finish", END)
    return graph.compile(checkpointer=saver)


async def run_controlled(value, _previous, requires_review, approve):
    graph = workflow(InMemorySaver())
    config = {"configurable": {"thread_id": str(uuid4())}}
    result = await graph.ainvoke({"value": value, "review": requires_review}, config)
    if result.get("__interrupt__"):
        await approve()
        result = await graph.ainvoke(Command(resume=True), config)
    return result["result"]
