import os
import unittest
from contextlib import nullcontext
from unittest.mock import Mock, patch

import requests
from fastapi import HTTPException
from langchain_core.language_models.fake_chat_models import FakeMessagesListChatModel
from langchain_core.messages import AIMessage
from langgraph.checkpoint.memory import InMemorySaver


class ScriptedModel(FakeMessagesListChatModel):
    def bind_tools(self, tools, **kwargs):
        return self


def proposal(tool):
    return AIMessage(content="", tool_calls=[{
        "id": "call",
        "name": tool,
        "args": {"name": "checkout", "version": "v1.0.0"},
    }])


class RetryTest(unittest.TestCase):
    def test_confirmations_and_lost_response(self):
        model = ScriptedModel(responses=[
            message
            for tool in ("deploy_service", "deploy_service", "retry_deploy", "retry_deploy", "retry_deploy")
            for message in (proposal(tool), AIMessage(content="Done"))
        ])
        with (
            patch.object(InMemorySaver, "setup", create=True),
            patch.dict(os.environ, DATABASE_URL="unused"),
            patch("langchain_google_genai.ChatGoogleGenerativeAI", return_value=model),
            patch("langgraph.checkpoint.postgres.PostgresSaver.from_conn_string",
                  return_value=nullcontext(InMemorySaver())),
        ):
            from mini_forge_llm.server import ChatRequest, ResumeRequest, agent, chat, resume

        def ask(message):
            return chat(ChatRequest(thread_id="test", message=message)).pending_confirmation

        def decide(card, decision="approve"):
            return resume(ResumeRequest(thread_id="test", confirmation_id=card.id, decision=decision))

        started = Mock(status_code=201, headers={}, text="started")
        replay = Mock(status_code=200, headers={"Idempotency-Replayed": "true"}, text="existing")
        replay.json.return_value = {"status": "queued"}
        with patch("mini_forge_llm.tools.requests.post") as post:
            post.side_effect = [started, replay, requests.Timeout(), replay, started]
            first = ask("deploy checkout v1.0.0")
            self.assertFalse(first.retry)
            decide(first)
            decide(ask("deploy checkout v1.0.0"))
            retry = ask("retry checkout v1.0.0")
            self.assertTrue(retry.retry)
            with self.assertRaises(HTTPException) as stale:
                decide(first)
            self.assertEqual(stale.exception.status_code, 409)
            decide(retry)
            state = agent.get_state({"configurable": {"thread_id": "test"}})
            self.assertIn("status=queued", state.values["messages"][-2].content)
            decide(ask("retry checkout v1.0.0"))
            decide(ask("retry checkout v1.0.0"), "reject")

            keys = [call.kwargs["headers"]["Idempotency-Key"] for call in post.call_args_list]
            self.assertEqual(len(keys), 5)
            self.assertEqual(keys[0], keys[1])
            self.assertEqual(keys[2], keys[3])
            self.assertEqual(len(set(keys)), 3)

    def test_interrupted_response_body(self):
        from mini_forge_llm.tools import retry_deploy

        replay = Mock(status_code=200, headers={"Idempotency-Replayed": "true"}, text="existing")
        replay.json.return_value = {"status": "deploying"}
        for second_response, expected in (
            (replay, "status=deploying"),
            (requests.exceptions.ChunkedEncodingError(), "status=unknown"),
        ):
            with self.subTest(expected=expected), patch("mini_forge_llm.tools.requests.post") as post:
                post.side_effect = [requests.exceptions.ChunkedEncodingError(), second_response]
                result = retry_deploy.invoke(
                    {"name": "checkout", "version": "v1.0.0"},
                    config={"configurable": {"confirmation_id": "body-drop"}},
                )
                self.assertIn(expected, result)
                self.assertEqual(post.call_count, 2)
                first, second = post.call_args_list
                self.assertEqual(first.kwargs["headers"]["Idempotency-Key"], "llm-agent-retry-body-drop")
                self.assertEqual(first, second)
