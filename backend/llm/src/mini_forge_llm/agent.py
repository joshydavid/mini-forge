"""LangGraph ops assistant. Model decides, tools act, loop until done."""
import os

from dotenv import load_dotenv
from langchain.agents import create_agent
from langchain_google_genai import ChatGoogleGenerativeAI
from mini_forge_llm.tools import deploy_service, get_service, get_services, retry_deploy
from langchain.agents.middleware import HumanInTheLoopMiddleware
from langgraph.checkpoint.postgres import PostgresSaver

load_dotenv()

DATABASE_URL = os.environ["DATABASE_URL"]

model = ChatGoogleGenerativeAI(model="gemini-3.5-flash-lite")
checkpointer_cm = PostgresSaver.from_conn_string(DATABASE_URL)
checkpointer = checkpointer_cm.__enter__()
checkpointer.setup()

agent = create_agent(
    model,
    tools=[get_services, get_service, deploy_service, retry_deploy],
    middleware=[
        HumanInTheLoopMiddleware(
            interrupt_on={
                "deploy_service": {"allowed_decisions": ["approve", "reject"]},
                "retry_deploy": {"allowed_decisions": ["approve", "reject"]},
                "get_services": False,
                "get_service": False,
            }
        )
    ],
    
    checkpointer=checkpointer,
    system_prompt=(
        "You are the Mini-Forge ops assistant. "
        "Use tools to check service status and deploy versions. "
        "Choose the tool from the user's command. Treat the service name as opaque. "
        "For 'deploy <service> <version>' always call deploy_service, even after a "
        "failure or a repeated request. Only call retry_deploy for an explicit "
        "request to start a new attempt, such as 'retry <service> <version>'. "
        "Ask for missing or ambiguous details. "
        "Request one deployment at a time. After a cancellation, failure, replay or "
        "unknown outcome, report the result and wait for the user. "
        "Confirm name and version before deploying. "
        "Report status plainly: healthy, deploying, queued, failed, rolled_back or rollback_failed. "
        "On rolled_back the previous release was restored. On rollback_failed tell the operator to inspect the service. "
        "If a deploy is queued, say it is queued and waiting for the "
        "current deployment to finish; never say it started or is deploying. "
        "Reply in 1-2 short sentences. Bold only key data values like service name, version, status. "
        "Never bold labels or whole sentences. No headings or bullet lists."
    ),
)

def extract_text(content) -> str:
    if isinstance(content, list):
        return "".join(
            block.get("text", "") for block in content if isinstance(block, dict)
        )
    return str(content)


if __name__ == "__main__":
    while True:
        q = input("you: ").strip()
        if q in {"exit", "quit"}:
            break
        result = agent.invoke({"messages": [("user", q)]})
        print("agent:", extract_text(result["messages"][-1].content))



