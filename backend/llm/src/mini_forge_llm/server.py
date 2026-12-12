"""HTTP bridge so Ask Forge can talk to the agent.

Run: uv run mini-forge-llm
"""

import json

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware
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


class ToolCall(BaseModel):
    id: str
    name: str
    args: dict
    result: object | None = None


class ChatResponse(BaseModel):
    reply: str
    tool_calls: list[ToolCall] = []


@app.get("/healthz")
def healthz() -> dict:
    return {"status": "ok"}


@app.post("/chat", response_model=ChatResponse)
def chat(req: ChatRequest) -> ChatResponse:
    result = agent.invoke({"messages": [("user", req.message)]})
    messages = result["messages"]

    # Collect tool calls + their results so the UI can show
    # "Calling deploy_service(...)" chips and status cards.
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

    return ChatResponse(
        reply=extract_text(messages[-1].content),
        tool_calls=list(calls.values()),
    )


def main() -> None:
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8000)
