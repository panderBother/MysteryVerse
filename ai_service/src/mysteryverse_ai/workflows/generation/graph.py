from typing import TypedDict

from langgraph.graph import END, START, StateGraph
from langgraph.graph.state import CompiledStateGraph


class FoundationState(TypedDict, total=False):
    request_id: str


def _identity(state: FoundationState) -> FoundationState:
    return state


def build_foundation_graph() -> CompiledStateGraph[
    FoundationState, None, FoundationState, FoundationState
]:
    builder = StateGraph(FoundationState)
    builder.add_node("foundation", _identity)
    builder.add_edge(START, "foundation")
    builder.add_edge("foundation", END)
    return builder.compile()
