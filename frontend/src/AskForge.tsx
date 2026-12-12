import {
  AssistantModalPrimitive,
  AuiIf,
  AssistantRuntimeProvider,
  ComposerPrimitive,
  MessagePrimitive,
  ThreadPrimitive,
  useLocalRuntime,
  WebSpeechDictationAdapter,
  type ChatModelAdapter,
} from "@assistant-ui/react";
import { useEffect, useState } from "react";
import { MarkdownTextPrimitive } from "@assistant-ui/react-markdown";
import remarkGfm from "remark-gfm";

// Adapter: assistant-ui runtime -> Mini-Forge LLM server (/chat via Vite proxy)
const adapter: ChatModelAdapter = {
  async run({ messages, abortSignal }) {
    const last = messages.at(-1);
    const text =
      last?.content.find((part) => part.type === "text")?.text ?? "";
    const res = await fetch("/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message: text }),
      signal: abortSignal,
    });
    if (!res.ok) throw new Error(`LLM server ${res.status}`);
    const data = (await res.json()) as {
      reply: string;
      tool_calls?: {
        id: string;
        name: string;
        args: Record<string, unknown>;
        result?: unknown;
      }[];
    };
    return {
      content: [
        ...(data.tool_calls ?? []).map((c) => ({
          type: "tool-call" as const,
          toolCallId: c.id,
          toolName: c.name,
          args: c.args,
          argsText: JSON.stringify(c.args),
          result: c.result,
        })),
        { type: "text" as const, text: data.reply },
      ],
    };
  },
};


type Service = { name: string; team?: string; latest_version?: string; latest_status?: string; version?: string; status?: string };

function StatusCard({ service }: { service: Service }) {
  const status = service.latest_status ?? service.status ?? "never deployed";
  const version = service.latest_version ?? service.version;
  const ok = status === "healthy";
  return (
    <div className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-900/80 px-3 py-2">
      <div className="flex items-center gap-2.5">
        <span className={`h-2 w-2 rounded-full ${ok ? "bg-emerald-400" : "bg-amber-400 animate-pulse"}`} />
        <div>
          <p className="text-[13px] font-medium leading-tight text-zinc-100">{service.name}</p>
          <p className="text-[11px] leading-tight text-zinc-500">{version ?? "no version yet"}</p>
        </div>
      </div>
      <span className={`rounded-full px-2 py-0.5 text-xs ring-1 ${ok ? "bg-emerald-500/10 text-emerald-400 ring-emerald-500/20" : "bg-amber-500/10 text-amber-400 ring-amber-500/20"}`}>
        {status}
      </span>
    </div>
  );
}

function ToolCallView({ part }: { part: any }) {
  const displayArgs =
    part.toolName === "get_services" && !part.args?.team
      ? { team: "platform", ...(part.args ?? {}) }
      : (part.args ?? {});
  const args = Object.entries(displayArgs)
    .map(([k, v]) => `${k}=${JSON.stringify(v)}`)
    .join(", ");
  const result = part.result;
  const services: Service[] = Array.isArray(result)
    ? result
    : result && typeof result === "object" && "name" in result
      ? [result as Service]
      : [];
  return (
    <div className="flex flex-col gap-2">
      <details className="group">
        <summary className="flex cursor-pointer list-none items-center gap-1.5 font-mono text-[11px] text-zinc-500 hover:text-zinc-300">
          {result === undefined ? (
            <span className="h-2 w-2 shrink-0 animate-pulse rounded-full bg-amber-400" aria-label="Running" />
          ) : result && typeof result === "object" && "error" in result ? (
            <span className="grid h-3.5 w-3.5 shrink-0 place-items-center rounded-full bg-red-500/15 text-red-400" aria-label="Failed">
              <svg viewBox="0 0 24 24" className="h-2.5 w-2.5" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg>
            </span>
          ) : (
            <span className="grid h-3.5 w-3.5 shrink-0 place-items-center rounded-full bg-emerald-500/15 text-emerald-400" aria-label="Done">
              <svg viewBox="0 0 24 24" className="h-2.5 w-2.5" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"><path d="M20 6L9 17l-5-5" /></svg>
            </span>
          )}
          {part.toolName}({args}){" "}
          <span className="inline-block transition-transform group-open:rotate-90">›</span>
        </summary>
        <pre className="mt-1.5 overflow-x-auto rounded-lg bg-zinc-900 px-2.5 py-2 font-mono text-[11px] leading-relaxed text-zinc-500">
          {JSON.stringify(result, null, 2)}
        </pre>
      </details>
    </div>
  );
}

function UserMessage() {
  return (
    <MessagePrimitive.Root className="flex justify-end">
      <div className="max-w-[85%] rounded-2xl bg-[#333537] px-4 py-2.5 text-sm text-zinc-100">
        <MessagePrimitive.Parts />
      </div>
    </MessagePrimitive.Root>
  );
}

function AssistantMessage() {
  return (
    <MessagePrimitive.Root className="flex justify-start">
      <div className="flex w-full flex-col gap-2.5 text-sm leading-relaxed text-zinc-200">
        <MessagePrimitive.Parts>
          {({ part }) =>
            part.type === "text" ? (
              <MarkdownTextPrimitive remarkPlugins={[remarkGfm]} />
            ) : part.type === "tool-call" ? (
              <ToolCallView part={part} />
            ) : null
          }
        </MessagePrimitive.Parts>
      </div>
    </MessagePrimitive.Root>
  );
}

function Thread() {
  return (
    <ThreadPrimitive.Root className="flex min-h-0 flex-1 flex-col">
      <ThreadPrimitive.Viewport className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-4">
        <ThreadPrimitive.Empty>
          <div className="flex flex-col gap-2">
            <p className="bg-gradient-to-r from-blue-400 via-violet-400 to-pink-400 bg-clip-text pb-3 text-2xl font-medium text-transparent">Hello, Joshua</p>
            <p className="pb-2 text-sm text-zinc-400">Ask about services, or deploy a version.</p>
            {[
              "what services are running?",
              "what is apple-tv status?",
              ].map((s) => (
              <ThreadPrimitive.Suggestion
                key={s}
                prompt={s}
                method="replace"
                autoSend
                className="cursor-pointer self-start rounded-full border border-white/10 bg-white/5 px-3 py-1.5 text-xs text-zinc-300 hover:border-violet-400/60 hover:text-white"
              >
                {s}
              </ThreadPrimitive.Suggestion>
            ))}
          </div>
        </ThreadPrimitive.Empty>
        <ThreadPrimitive.Messages
          components={{ UserMessage, AssistantMessage }}
        />
        <AuiIf condition={(s) => s.thread.isRunning}>
          <div className="flex items-center gap-1.5 py-1" aria-label="Thinking">
            {[0, 1, 2].map((i) => (
              <span
                key={i}
                className="h-1.5 w-1.5 animate-pulse rounded-full bg-zinc-400 [animation-duration:1.2s]"
                style={{ animationDelay: `${i * 200}ms` }}
              />
            ))}
          </div>
        </AuiIf>
      </ThreadPrimitive.Viewport>
      <ComposerPrimitive.Root className="m-3 flex h-14 shrink-0 items-center gap-2 rounded-full bg-[#282a2c] p-1.5 pl-2">
        <ComposerPrimitive.Input
          rows={1}
          placeholder="Message"
          className="h-10 max-h-10 flex-1 resize-none bg-transparent px-3 py-2 text-sm text-zinc-100 placeholder-zinc-500 focus:outline-none"
        />
        <ComposerPrimitive.Dictate
          aria-label="Voice input"
          className="flex h-10 w-10 shrink-0 cursor-pointer items-center justify-center rounded-full border border-zinc-700 text-zinc-300 hover:border-violet-500 hover:text-white disabled:cursor-not-allowed disabled:opacity-50"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <rect x="9" y="2" width="6" height="12" rx="3" stroke="currentColor" strokeWidth="2" />
            <path d="M5 10a7 7 0 0 0 14 0M12 19v3" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
          </svg>
        </ComposerPrimitive.Dictate>
        <ComposerPrimitive.Send
          aria-label="Send message"
          className="flex h-10 w-10 shrink-0 cursor-pointer items-center justify-center rounded-full bg-gradient-to-br from-violet-600 to-fuchsia-600 text-white shadow-lg shadow-violet-900/40 hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <path d="M12 19V5M5 12l7-7 7 7" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </ComposerPrimitive.Send>
      </ComposerPrimitive.Root>
    </ThreadPrimitive.Root>
  );
}

export default function AskForge() {
  const bgKeyframes = `@keyframes askforge-bg { from { background-position: 0% 0%; } to { background-position: 100% 100%; } }`;
  const runtime = useLocalRuntime(adapter, {
    adapters: { dictation: new WebSpeechDictationAdapter() },
  });
  const [open, setOpen] = useState(false);
  const [chatKey, setChatKey] = useState(0);
  useEffect(() => {
    document.body.style.overflow = open ? "hidden" : "";
    return () => {
      document.body.style.overflow = "";
    };
  }, [open]);
  return (
    <AssistantRuntimeProvider key={chatKey} runtime={runtime}>
      <style>{bgKeyframes}</style>
      <AssistantModalPrimitive.Root open={open} onOpenChange={setOpen}>
        {open && (
          <div
            className="fixed inset-0 z-40 bg-black/60 backdrop-blur-sm"
            onClick={() => setOpen(false)}
          />
        )}
        <AssistantModalPrimitive.Anchor className="fixed right-6 bottom-6 z-50">
          <AssistantModalPrimitive.Trigger
            aria-label="Open Ask Forge"
            className="group relative flex h-14 w-14 cursor-pointer items-center justify-center rounded-full border border-violet-900 bg-zinc-900 shadow-[0_10px_28px_-8px_rgba(124,58,237,0.45)] transition hover:border-violet-700 hover:scale-105"
          >
            <span aria-hidden="true" className="h-7 w-7 rounded-full bg-gradient-to-br from-violet-500 via-cyan-400 to-pink-400 bg-[length:200%_200%] animate-pulse [animation-duration:4s] shadow-[0_0_18px_rgba(167,139,250,0.55)]" />
          </AssistantModalPrimitive.Trigger>
        </AssistantModalPrimitive.Anchor>
        <AssistantModalPrimitive.Content side="top" align="end" sideOffset={12} style={{ background: "linear-gradient(160deg,#3b2f5e,#1e1f20 45%,#241d3d)", backgroundSize: "200% 200%", animation: "askforge-bg 12s ease-in-out infinite alternate" }} className="z-50 flex h-[640px] max-h-[calc(100vh-7rem)] w-[460px] max-w-[calc(100vw-3rem)] flex-col overflow-hidden rounded-3xl border border-white/10  shadow-[0_16px_44px_-14px_rgba(124,58,237,0.28),0_12px_28px_rgba(0,0,0,0.5)] backdrop-blur-xl">
          <div className="flex items-center justify-between px-5 py-4">
            <p className="bg-gradient-to-r from-violet-300 via-cyan-300 to-pink-300 bg-clip-text text-lg font-semibold text-transparent">Ask Forge</p>
            <button aria-label="Close chat" onClick={() => setOpen(false)} className="grid h-8 w-8 place-items-center rounded-full cursor-pointer text-zinc-400 transition hover:bg-white/10 hover:text-zinc-100">
              <svg viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg>
            </button>
          </div>
          <Thread />
        </AssistantModalPrimitive.Content>
      </AssistantModalPrimitive.Root>
    </AssistantRuntimeProvider>
  );
}
