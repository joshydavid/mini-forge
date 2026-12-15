"""HTTP bridge so Ask Forge can talk to the agent.

Run: uv run mini-forge-llm
"""

import json

from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from langgraph.types import Command
from pydantic import BaseModel

from mini_forge_llm.agent import agent, extract_text

app = FastAPI(title="Ask Forge")

app.add_middleware(
    CORSMiddleware,
    allow_origins=["http://localhost:5173", "http://YOUR-VM-IP:5173"],
    allow_methods=["POST", "GET"],
    allow_headers=["Content-Type"],
)


class ChatRequest(BaseModel):
    message: str
    thread_id: str


class ResumeRequest(BaseModel):
    thread_id: str
    decision: str  # "approve" or "reject"


class PendingConfirmation(BaseModel):
    name: str
    version: str


class ToolCall(BaseModel):
    id: str
    name: str
    args: dict
    result: object | None = None


class ChatResponse(BaseModel):
    reply: str
    tool_calls: list[ToolCall] = []
    status: str = "completed"
    pending_confirmation: PendingConfirmation | None = None


def collect(messages) -> tuple[str, list[ToolCall]]:
    """Collect tool calls + results so the UI can show chips."""
    calls: dict[str, ToolCall] = {}
    for msg in messages:
        for call in getattr(msg, "tool_calls", None) or []:
            calls[call["id"]] = ToolCall(
                id=call["id"], name=call["name"], args=call.get("args", {})
            )
        if getattr(msg, "type", None) == "tool":
            entry = calls.get(getattr(msg, "tool_call_id", ""))
            if entry is not None:
                try:
                    entry.result = json.loads(msg.content)
                except (TypeError, ValueError):
                    entry.result = msg.content
    reply = extract_text(messages[-1].content) if messages else ""
    return reply, list(calls.values())


def action_args(action: dict) -> dict:
    """Read tool arguments from an interrupt action, either key shape."""
    print("ACTION:", action, flush=True)
    return action.get("arguments") or action.get("args") or {}


def pending_action(config) -> dict | None:
    """Return the pending deploy action for this thread, if any."""
    state = agent.get_state(config)
    for task in state.tasks:
        for interrupt in getattr(task, "interrupts", []) or []:
            actions = interrupt.value.get("action_requests") or []
            if actions:
                return actions[0]
    return None


def confirmation_response(action: dict) -> ChatResponse:
    args = action_args(action)
    return ChatResponse(
        reply=f"Deploy **{args['name']}** **{args['version']}**?",
        status="awaiting_confirmation",
        pending_confirmation=PendingConfirmation(
            name=args["name"], version=args["version"]
        ),
    )


@app.get("/healthz")
def healthz() -> dict:
    return {"status": "ok"}


@app.post("/chat", response_model=ChatResponse)
def chat(req: ChatRequest) -> ChatResponse:
    config = {"configurable": {"thread_id": req.thread_id}}

    if pending_action(config) is not None:
        raise HTTPException(
            status_code=409,
            detail="A deploy confirmation is already pending on this thread.",
        )

    before = len(agent.get_state(config).values.get("messages", []))
    result = agent.invoke(
        {"messages": [("user", req.message)]},
        config=config,
        version="v2",
    )

    if result.interrupts:
        return confirmation_response(
            result.interrupts[0].value["action_requests"][0]
        )

    messages = result.value["messages"][before:]
    reply, tool_calls = collect(messages)
    return ChatResponse(reply=reply, tool_calls=tool_calls)


@app.post("/chat/resume", response_model=ChatResponse)
def resume(req: ResumeRequest) -> ChatResponse:
    config = {"configurable": {"thread_id": req.thread_id}}

    if pending_action(config) is None:
        raise HTTPException(
            status_code=409,
            detail="No deploy confirmation is pending on this thread.",
        )

    if req.decision == "approve":
        decision = {"type": "approve"}
    elif req.decision == "reject":
        decision = {
            "type": "reject",
            "message": "User cancelled this deploy. Do not retry this tool call.",
        }
    else:
        raise HTTPException(status_code=400, detail="decision must be approve or reject")

    before = len(agent.get_state(config).values.get("messages", []))
    result = agent.invoke(
        Command(resume={"decisions": [decision]}),
        config=config,
        version="v2",
    )

    if result.interrupts:
        return confirmation_response(
            result.interrupts[0].value["action_requests"][0]
        )

    messages = result.value["messages"][before:]
    reply, tool_calls = collect(messages)
    return ChatResponse(reply=reply, tool_calls=tool_calls)


def main() -> None:
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8000)