"""HTTP bridge so Ask Forge can talk to the agent.

Run: uv run mini-forge-llm
"""

import json

from fastapi import FastAPI, HTTPException
from fastapi.middleware.cors import CORSMiddleware
from langgraph.types import Command, Interrupt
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
    confirmation_id: str
    thread_id: str
    decision: str  # "approve" or "reject"


class PendingConfirmation(BaseModel):
    id: str
    retry: bool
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
    """Match tool results to their calls for the interactive response."""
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
    return action.get("arguments") or action.get("args") or {}


def pending_action(config) -> Interrupt | None:
    """Return the checkpointed confirmation so a stale decision cannot approve a retry."""
    for task in agent.get_state(config).tasks:
        for interrupt in task.interrupts:
            if interrupt.value.get("action_requests"):
                return interrupt
    return None


def confirmation_response(interrupt: Interrupt) -> ChatResponse:
    action = interrupt.value["action_requests"][0]
    args = action_args(action)
    retry = action["name"] == "retry_deploy"
    verb = "Retry deployment of" if retry else "Deploy"
    return ChatResponse(
        reply=f"{verb} **{args['name']}** **{args['version']}**?",
        status="awaiting_confirmation",
        pending_confirmation=PendingConfirmation(
            id=interrupt.id, retry=retry, name=args["name"], version=args["version"]
        ),
    )


@app.get("/healthz")
def healthz() -> dict:
    return {"status": "ok"}


@app.post("/chat", response_model=ChatResponse)
def chat(req: ChatRequest) -> ChatResponse:
    config = {"configurable": {"thread_id": req.thread_id}}

    pending = pending_action(config)
    if pending is not None:
        # The original HTTP response may have been lost after checkpointing.
        # Return the same decision without running the new message.
        raise HTTPException(status_code=409, detail=confirmation_response(pending).model_dump())

    before = len(agent.get_state(config).values.get("messages", []))
    result = agent.invoke(
        {"messages": [("user", req.message)]},
        config=config,
        version="v2",
    )

    if result.interrupts:
        return confirmation_response(result.interrupts[0])

    messages = result.value["messages"][before:]
    reply, tool_calls = collect(messages)
    return ChatResponse(reply=reply, tool_calls=tool_calls)


@app.post("/chat/resume", response_model=ChatResponse)
def resume(req: ResumeRequest) -> ChatResponse:
    config = {"configurable": {"thread_id": req.thread_id}}

    pending = pending_action(config)
    if pending is not None and pending.id != req.confirmation_id:
        # A lost resume response may have contained the next approval.
        # Never apply the previous decision to this new interrupt.
        raise HTTPException(status_code=409, detail=confirmation_response(pending).model_dump())
    if pending is None:
        raise HTTPException(
            status_code=409,
            detail="This confirmation is no longer pending.",
        )

    config["configurable"]["confirmation_id"] = pending.id
    if req.decision == "approve":
        decision = {"type": "approve"}
    elif req.decision == "reject":
        decision = {
            "type": "reject",
            "message": "User cancelled this deploy. Do not retry this tool call.",
        }
    else:
        raise HTTPException(status_code=400, detail="decision must be approve or reject")

    # The approval interrupted the agent after it requested the tool.
    # Include that request so collect can match the resumed tool result.
    before = len(agent.get_state(config).values.get("messages", [])) - 1
    result = agent.invoke(
        Command(resume={pending.id: {"decisions": [decision]}}),
        config=config,
        version="v2",
    )

    if result.interrupts:
        return confirmation_response(result.interrupts[0])

    messages = result.value["messages"][before:]
    reply, tool_calls = collect(messages)
    return ChatResponse(reply=reply, tool_calls=tool_calls)


def main() -> None:
    import uvicorn

    uvicorn.run(app, host="0.0.0.0", port=8000)