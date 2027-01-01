import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { ArrowUp, Mic, Sparkles, Square, X } from "lucide-react";
import type { Service } from "./types";
import {
  Chat,
  postChat,
  StaleConfirmation,
  IncompatibleConfirmation,
  type Decision,
  type Turn,
} from "./ask-forge/chat";

const Surface = lazy(() => {
  // OpenUI checks this flag when its web entry loads in development.
  if (import.meta.env.DEV) {
    Reflect.set(globalThis, Symbol.for("openui.devtools.autoMount"), true);
  }
  return import("./ask-forge/Surface");
});

// Plain HTTP on the VM may lack randomUUID. Keep the thread through close/reopen.
const thread =
  crypto.randomUUID?.() ??
  `${Date.now()}-${Math.random().toString(36).slice(2)}`;

type Recognition = {
  start(): void;
  stop(): void;
  abort(): void;
  onresult: (event: { results: SpeechRecognitionResultList }) => void;
  onend: () => void;
  onerror: () => void;
};
const speech = window as Window & {
  SpeechRecognition?: new () => Recognition;
  webkitSpeechRecognition?: new () => Recognition;
};
const Dictation = speech.SpeechRecognition ?? speech.webkitSpeechRecognition;

function Composer({
  blocked,
  pending,
  send,
}: {
  blocked: boolean;
  pending: boolean;
  send: (text: string) => void;
}) {
  const [draft, setDraft] = useState("");
  const [voiceError, setVoiceError] = useState(false);
  const [mic, setMic] = useState<Recognition | null>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (!blocked) input.current?.focus();
    return () => mic?.abort();
  }, [blocked, mic]);

  function dictate() {
    if (mic) return mic.stop();
    if (!Dictation) return;
    setVoiceError(false);
    const recognition = new Dictation();
    recognition.onresult = ({ results }) =>
      setDraft((prev) =>
        [prev.trim(), results[0][0].transcript].filter(Boolean).join(" "),
      );
    recognition.onend = () => setMic(null);
    recognition.onerror = () => setVoiceError(true);
    try {
      recognition.start();
      setMic(recognition);
    } catch {
      setVoiceError(true);
    }
  }

  return (
    <form
      className="mx-3 mt-3 mb-[max(12px,env(safe-area-inset-bottom))] flex flex-wrap items-end gap-1 rounded-[22px] border border-white/15 bg-zinc-800/90 p-2.5 transition focus-within:border-violet-300/60 sm:mx-6 sm:mb-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!draft.trim() || blocked || mic) return;
        send(draft.trim());
        setDraft("");
      }}
    >
      {voiceError && (
        <span className="w-full pl-2 text-orange-200" role="alert">
          Voice input unavailable. Type your message below.
        </span>
      )}
      <textarea
        className="field-sizing-content max-h-32 min-w-0 flex-1 resize-none p-2 text-base outline-none placeholder:text-zinc-400 sm:text-sm"
        aria-label="Message Ask Forge"
        ref={input}
        rows={1}
        disabled={blocked}
        placeholder={
          pending
            ? "Review above"
            : blocked
              ? "Thinking…"
              : mic
                ? "Listening…"
                : "Ask Forge…"
        }
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            e.currentTarget.form?.requestSubmit();
          }
        }}
      />
      {Dictation && (
        <button
          className="rounded-xl p-2.5 text-zinc-300 hover:bg-white/10"
          type="button"
          disabled={blocked}
          aria-label={mic ? "Stop listening" : "Voice input"}
          onClick={dictate}
        >
          {mic ? <Square size={16} /> : <Mic size={18} />}
        </button>
      )}
      <button
        className="rounded-xl bg-violet-300 p-2.5 text-violet-950 enabled:hover:bg-violet-200"
        type="submit"
        disabled={blocked || !draft.trim() || !!mic}
        aria-label="Send message"
      >
        <ArrowUp size={20} />
      </button>
    </form>
  );
}

type Props = {
  services: Service[];
  selected: Service | null;
  onDeploy: () => void;
};

export default function AskForge({ services, selected, onDeploy }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const log = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [busy, setBusy] = useState(false);
  const [resend, setResend] = useState<Decision | null>(null);
  const active = useRef(false);
  const last = turns.at(-1);
  const pending = last?.answer?.pending_confirmation;
  const locked = busy || !!pending;

  useEffect(() => {
    if (!open) return;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = overflow;
    };
  }, [open]);

  useEffect(() => {
    if (!open || !log.current) return;
    const viewport = log.current;
    const newest = viewport.lastElementChild;
    if (!newest) return;
    const scroll = () => {
      viewport.scrollTop = Math.min(
        viewport.scrollHeight,
        newest.getBoundingClientRect().top -
          viewport.getBoundingClientRect().top +
          viewport.scrollTop -
          16,
      );
    };
    scroll();
    const observer = new ResizeObserver(scroll);
    observer.observe(newest);
    return () => observer.disconnect();
  }, [open, turns, busy, resend]);

  async function submit(message: string, decision?: Decision) {
    if (
      active.current ||
      !!pending !== !!decision ||
      (resend && resend !== decision)
    )
      return;
    active.current = true;
    setBusy(true);
    if (message) setTurns([...turns, { message }]);
    const prior = decision ? turns.slice(0, -1) : turns;
    const current = decision ? { ...last, decision } : { message };
    try {
      const { recovered, ...answer } = await postChat(
        thread,
        message,
        pending?.id,
        decision,
      );
      if (recovered && decision) {
        setTurns([
          ...prior,
          { ...last, decision: "closed" },
          { answer, recovered },
        ]);
      } else {
        setTurns([...prior, current, { answer, recovered }]);
      }
      setResend(null);
      if (decision === "approve") onDeploy();
    } catch (error) {
      const incompatible = error instanceof IncompatibleConfirmation;
      const stale = error instanceof StaleConfirmation;
      if (decision && !stale && !incompatible) {
        setResend(decision);
        return;
      }
      const text = incompatible
        ? error.message
        : stale
          ? "This confirmation has closed. Check deployment history before requesting another attempt."
          : "Ask Forge could not complete this request. Check your connection and try again.";
      const failure = { error: text, reload: incompatible };
      setTurns(
        decision
          ? [...prior, { ...last, decision: "closed" }, failure]
          : [...turns, { message, ...failure }],
      );
      setResend(null);
    } finally {
      active.current = false;
      setBusy(false);
    }
  }

  return (
    <>
      <button
        className="fixed right-4 bottom-4 z-30 flex cursor-pointer items-center gap-2.5 rounded-full border border-violet-300/30 bg-linear-to-br from-violet-900 to-zinc-900 px-5 py-3 text-sm font-semibold text-violet-50 shadow-xl transition hover:scale-105 hover:border-violet-300 sm:right-6 sm:bottom-6"
        aria-label="Open Ask Forge"
        onClick={() => {
          dialog.current?.showModal();
          setOpen(true);
        }}
      >
        <Sparkles size={21} className="text-violet-300" aria-hidden="true" />{" "}
        Ask Forge
      </button>
      <dialog
        ref={dialog}
        className="m-auto h-dvh max-h-dvh w-full max-w-full overflow-hidden bg-zinc-950 text-sm leading-relaxed text-zinc-100 shadow-2xl backdrop:bg-black/70 backdrop:backdrop-blur-sm sm:h-[min(850px,92dvh)] sm:w-[min(760px,95vw)] sm:rounded-3xl sm:border sm:border-white/15 [color-scheme:dark] [&_button:enabled]:cursor-pointer [&_button:disabled]:opacity-50 [&_button:focus-visible]:outline-2 [&_button:focus-visible]:outline-offset-2 [&_button:focus-visible]:outline-violet-300"
        aria-labelledby="af-title"
        onClose={() => setOpen(false)}
        onClick={(e) => {
          if (e.target === dialog.current) dialog.current?.close();
        }}
      >
        {open && (
          <div className="flex h-full flex-col bg-[radial-gradient(ellipse_at_top,rgba(121,86,200,0.16),transparent_60%)]">
            <header className="flex items-center gap-2.5 border-b border-white/10 px-4 py-3 sm:px-6">
              <Sparkles
                size={21}
                className="text-violet-300"
                aria-hidden="true"
              />
              <h2
                className="text-lg font-semibold tracking-tight"
                id="af-title"
              >
                Ask Forge
              </h2>
              <button
                className="ml-auto rounded-full p-2 text-zinc-400 hover:bg-white/10 hover:text-white"
                aria-label="Close chat"
                onClick={() => dialog.current?.close()}
              >
                <X size={19} />
              </button>
            </header>
            <Chat.Provider
              value={{
                services,
                selected,
                locked,
                busy,
                resend,
                send: (text) => void submit(text),
                decide: (decision) => void submit("", decision),
              }}
            >
              <div
                className="min-h-0 flex-1 space-y-5 overflow-y-auto overscroll-contain px-4 py-6 [scrollbar-color:#494853_transparent] sm:px-10"
                ref={log}
                role="log"
                aria-label="Conversation"
              >
                <Suspense fallback={<p role="status">Opening Ask Forge…</p>}>
                  {!turns.length && <Surface />}
                  {turns.map((turn, i) => (
                    <Surface key={i} turn={turn} />
                  ))}
                  {busy && !pending && <Surface thinking />}
                </Suspense>
              </div>
              <Composer pending={!!pending} blocked={locked} send={submit} />
            </Chat.Provider>
          </div>
        )}
      </dialog>
    </>
  );
}
