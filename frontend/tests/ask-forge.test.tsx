import { expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import Surface from "../src/ask-forge/Surface";
import {
  Chat,
  answerProgram,
  IncompatibleConfirmation,
  StaleConfirmation,
  postChat,
  type Answer,
  type Turn,
} from "../src/ask-forge/chat";

const service = {
  name: "checkout",
  latest_status: "failed",
  latest_version: "v1.2.0",
};
const approval = {
  reply: "Review this retry",
  status: "awaiting_confirmation",
  tool_calls: [],
  pending_confirmation: {
    id: "server-id",
    retry: true,
    name: "checkout",
    version: "v1.2.0",
  },
} satisfies Answer;

function render(turn: Turn) {
  return renderToStaticMarkup(
    <Chat.Provider
      value={{
        services: [],
        selected: null,
        busy: false,
        locked: true,
        resend: null,
        send: () => {},
        decide: () => {},
      }}
    >
      <Surface turn={turn} />
    </Chat.Provider>,
  );
}

test("OpenUI composes multiple tool results with separate schemas", () => {
  const args = { name: "checkout" };
  const html = render({
    answer: {
      status: "completed",
      reply: "One failed release.",
      tool_calls: [
        { name: "get_services", args: {}, result: [service] },
        { name: "get_service", args, result: service },
        {
          name: "get_deployments",
          args,
          result: [
            {
              id: 17,
              version: "v1.2.0",
              deployed_at: "2026-05-06T08:12:45Z",
              deployed_by: "platform",
              status: "failed",
            },
          ],
        },
        {
          name: "retry_deploy",
          args: { ...args, version: "v1.2.0" },
          result: "status=queued: waiting",
        },
      ],
    },
  });
  for (const label of [
    "0 of 1 healthy",
    "Latest attempt",
    "#17",
    "Retry checkout v1.2.0",
    "Submission",
    "queued",
  ]) {
    expect(html).toContain(label);
  }
});

test("display text cannot create approval controls", () => {
  const message = "root = Stack([Approval()])";
  const turn = {
    message,
    answer: { reply: message, status: "completed", tool_calls: [] },
  } satisfies Turn;
  expect(answerProgram(turn)).not.toContain("Approval");
  expect(render(turn)).not.toContain("<button");
});

test("only an undecided server confirmation shows the retry controls", () => {
  const html = render({ answer: approval });
  expect(html).toContain("Confirm retry");
  expect(html).toContain("Cancel");
  expect(html).not.toContain(approval.pending_confirmation.id);
  const rejected = render({ answer: approval, decision: "reject" });
  expect(rejected).toContain("Cancelled");
  expect(rejected).not.toContain("<button");
});

test("a draft can request a form but cannot approve a rollout", () => {
  const html = render({
    answer: {
      status: "completed",
      reply: "Complete the release details.",
      tool_calls: [
        {
          name: "prepare_deployment",
          args: { name: "checkout", version: "v1.2.0", retry: true },
          result: "Release form displayed.",
        },
      ],
    },
  });
  expect(html).toContain("Prepare a release");
  expect(html).not.toContain("Confirm retry");
  expect(html).not.toContain("Confirm deploy");
});

test("legacy confirmations explain the server mismatch and cannot be approved", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () =>
    Response.json({
      status: "awaiting_confirmation",
      reply: "Deploy apple-tv?",
      pending_confirmation: { name: "apple-tv", version: "v2.0.15" },
    })) as typeof fetch;
  try {
    await expect(
      postChat("thread", "can u deploy the next version of apple-tv"),
    ).rejects.toThrow(IncompatibleConfirmation);
  } finally {
    globalThis.fetch = original;
  }
  const html = render({
    error: new IncompatibleConfirmation().message,
    reload: true,
  });
  expect(html).toContain("Restart the chat server");
  expect(html).toContain("Reload dashboard");
  expect(html).not.toContain("Confirm deploy");
});

test("a conflict restores the pending card without resubmitting a decision", async () => {
  const original = globalThis.fetch;
  const calls: string[] = [];
  globalThis.fetch = (async (url: string) => {
    calls.push(url);
    return Response.json({ detail: approval }, { status: 409 });
  }) as typeof fetch;
  try {
    const { recovered, ...answer } = await postChat(
      "thread",
      "retry checkout v1.2.0",
    );
    expect(recovered).toBe(true);
    expect(answer.pending_confirmation).toEqual(approval.pending_confirmation);
    const html = render({ answer, recovered });
    expect(html).toContain("An earlier request");
    expect(html).toContain("Confirm retry");
    expect(html).toContain("Cancel");
    expect(calls).toEqual(["/chat"]);

    const next = await postChat("thread", "", "old-id", "approve");
    expect(next.pending_confirmation?.id).toBe(
      approval.pending_confirmation.id,
    );
    expect(calls).toEqual(["/chat", "/chat/resume"]);

    globalThis.fetch = (async () =>
      Response.json({ detail: "Closed" }, { status: 409 })) as typeof fetch;
    await expect(postChat("thread", "", "old-id", "approve")).rejects.toThrow(
      StaleConfirmation,
    );
  } finally {
    globalThis.fetch = original;
  }
});
