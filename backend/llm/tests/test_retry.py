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
        model.responses.extend([
            AIMessage(content="", tool_calls=[{
                "id": "draft", "name": "prepare_deployment", "args": {"name": "apple-tv"},
            }]),
            AIMessage(content="Choose the version to review."),
            AIMessage(content="", tool_calls=[{
                "id": "review", "name": "deploy_service",
                "args": {"name": "apple-tv", "version": "v2.0.15"},
            }]),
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
            # Lose the response containing the first card, then ask again.
            # The same thread must return its existing card without submitting.
            with self.assertRaises(HTTPException) as conflict:
                ask("deploy checkout v1.0.0")
            self.assertEqual(conflict.exception.status_code, 409)
            self.assertEqual(conflict.exception.detail["pending_confirmation"], first.model_dump())
            post.assert_not_called()
            submitted = decide(first)
            self.assertEqual(submitted.tool_calls[0].name, "deploy_service")
            self.assertEqual(submitted.tool_calls[0].args["name"], "checkout")
            self.assertIn("status=deploying", submitted.tool_calls[0].result)
            decide(ask("deploy checkout v1.0.0"))
            retry = ask("retry checkout v1.0.0")
            self.assertTrue(retry.retry)
            with self.assertRaises(HTTPException) as stale:
                decide(first)
            self.assertEqual(stale.exception.status_code, 409)
            self.assertEqual(stale.exception.detail["pending_confirmation"], retry.model_dump())
            self.assertEqual(post.call_count, 2)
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

        with patch("mini_forge_llm.tools.requests.post") as post:
            draft = chat(ChatRequest(thread_id="status", message="can u deploy the next version of apple-tv"))
            self.assertEqual(draft.tool_calls[0].name, "prepare_deployment")
            self.assertIsNone(draft.pending_confirmation)
            response = chat(ChatRequest(thread_id="status", message="deploy apple-tv v2.0.15"))
            card = response.pending_confirmation
            self.assertTrue(card.id)
            self.assertFalse(card.retry)
            self.assertEqual((card.name, card.version), ("apple-tv", "v2.0.15"))
            post.assert_not_called()

    def test_history_cards(self):
        from langchain_core.messages import ToolMessage
        from mini_forge_llm.server import collect
        from mini_forge_llm.tools import get_deployments

        call = AIMessage(content="", tool_calls=[{
            "id": "history",
            "name": "get_deployments",
            "args": {"name": "checkout"},
        }])
        rows = [{"id": i, "version": "v1.0.0"} for i in range(12, 0, -1)]
        for payload in ([], rows):
            with self.subTest(size=len(payload)), patch("mini_forge_llm.tools.requests.get") as get:
                get.return_value.json.return_value = payload
                result = get_deployments.invoke({"name": "checkout"})
                self.assertTrue(get.call_args.args[0].endswith("/services/checkout/deployments"))
                _, calls = collect([call, ToolMessage(content=result, tool_call_id="history"),
                                    AIMessage(content="Recent attempts")])
                self.assertEqual(calls[0].result, payload[:10])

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
