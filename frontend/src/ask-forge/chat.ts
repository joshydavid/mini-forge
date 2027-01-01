import { z } from "zod";
import { createContext } from "react";
import type { Service } from "../types";

const confirmation = z.object({
  id: z.string().min(1),
  name: z.string().min(1),
  version: z.string().min(1),
  retry: z.boolean(),
});

const response = z.object({
  reply: z.string(),
  tool_calls: z
    .array(
      z.object({
        name: z.string(),
        args: z.record(z.string(), z.unknown()),
        result: z.unknown(),
      }),
    )
    .default([]),
  status: z.enum(["completed", "awaiting_confirmation"]),
  pending_confirmation: confirmation.nullish(),
});

export type Answer = z.infer<typeof response>;
export type Decision = "approve" | "reject";
export type Turn = {
  message?: string;
  answer?: Answer;
  decision?: Decision | "closed";
  error?: string;
  reload?: boolean;
  recovered?: boolean;
};

export const Chat = createContext<{
  services: Service[];
  selected: Service | null;
  locked: boolean;
  busy: boolean;
  resend: Decision | null;
  turn?: Turn;
  send: (message: string) => void;
  decide: (decision: Decision) => void;
} | null>(null);

export class StaleConfirmation extends Error {}
export class IncompatibleConfirmation extends Error {
  constructor() {
    super(
      "Ask Forge received incomplete confirmation details. Restart the chat server with the latest code, then reload the dashboard.",
    );
  }
}

export async function postChat(
  thread: string,
  message: string,
  id?: string,
  decision?: Decision,
) {
  const res = await fetch(id ? "/chat/resume" : "/chat", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(
      id
        ? { thread_id: thread, confirmation_id: id, decision }
        : { thread_id: thread, message },
    ),
    signal: AbortSignal.timeout(90000),
  });
  const recovered = res.status === 409;
  if (!res.ok && !recovered)
    throw new Error(`Chat unavailable (HTTP ${res.status}).`);
  const payload = await res.json();
  const body = recovered ? payload?.detail : payload;
  if (recovered && body?.status !== "awaiting_confirmation") {
    if (id) throw new StaleConfirmation();
    throw new IncompatibleConfirmation();
  }
  const parsed = response.safeParse(body);
  if (!parsed.success) {
    if (body?.status === "awaiting_confirmation")
      throw new IncompatibleConfirmation();
    throw parsed.error;
  }
  const data = parsed.data;
  if (
    (data.status === "awaiting_confirmation") !==
    !!data.pending_confirmation
  ) {
    throw new IncompatibleConfirmation();
  }
  return { ...data, recovered };
}

// Only component names and numeric result indexes enter the OpenUI program.
// Tool payloads, messages and approval IDs stay in the current turn's context.
const views = new Map([
  ["get_services", "Fleet"],
  ["get_service", "Snapshot"],
  ["get_deployments", "History"],
  ["prepare_deployment", "Draft"],
  ["deploy_service", "Rollout"],
  ["retry_deploy", "Rollout"],
]);

export function answerProgram(turn: Turn) {
  const parts: string[] = [];
  if (turn.message) parts.push("Question()");
  if (turn.answer) {
    if (turn.answer.status === "completed" && turn.answer.reply)
      parts.push("Reply()");
    turn.answer.tool_calls.forEach((call, i) => {
      const view = views.get(call.name) ?? "Details";
      if (call.result != null) parts.push(`${view}(${i})`);
    });
    if (turn.answer.status === "awaiting_confirmation")
      parts.push("Approval()");
  }
  if (turn.error) parts.push("Failure()");
  return `root = Stack([${parts.join(", ")}])`;
}
