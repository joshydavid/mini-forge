import {
  createLibrary,
  defineComponent,
  Renderer,
} from "@openuidev/react-lang";
import { z } from "zod";
import { use, useState } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import {
  ArrowRight,
  Boxes,
  ChevronRight,
  CircleAlert,
  History as HistoryIcon,
  Layers,
  RefreshCw,
  Rocket,
  RotateCcw,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { Chat, answerProgram, type Turn } from "./chat";

const action =
  "inline-flex items-center justify-center gap-2 rounded-xl border border-white/15 bg-white/5 px-3 py-2 text-[13px] font-medium text-zinc-200 enabled:hover:border-violet-300/50 enabled:hover:bg-violet-300/10";
const primary =
  "inline-flex items-center justify-center gap-2 rounded-xl bg-violet-300 px-4 py-2 text-[13px] font-semibold text-violet-950 enabled:hover:bg-violet-200";
const actions = "mt-4 flex flex-wrap items-center gap-2";
const panel = "rounded-2xl border border-white/10 bg-zinc-900 p-4 sm:p-5";
const heading =
  "mb-3 flex flex-wrap items-center gap-2.5 text-base font-semibold tracking-tight [&>svg]:text-violet-300 [&>span]:ml-auto [&>span]:text-xs [&>span]:font-normal [&>span]:tracking-normal [&>span]:text-zinc-400";
const line =
  "flex w-full flex-wrap items-center gap-2.5 border-t border-white/10 py-3 text-left";
const field =
  "mt-1.5 block w-full rounded-lg border border-white/15 bg-zinc-900 p-2.5 text-sm text-white focus:border-violet-300";
const tones: Record<string, string> = {
  healthy: "text-emerald-300",
  deploying: "text-sky-300",
  queued: "text-sky-300",
  failed: "text-rose-300",
  error: "text-rose-300",
  rolled_back: "text-amber-300",
  rollback_failed: "text-rose-300",
  unknown: "text-amber-300",
};

const service = z.object({
  name: z.string().min(1),
  owner_team: z.string().optional(),
  latest_status: z.string().nullish(),
  latest_version: z.string().nullish(),
});
const attempt = z.object({
  id: z.number(),
  version: z.string(),
  status: z.string(),
  deployed_at: z.string(),
  deployed_by: z.string(),
});

function Badge({ status }: { status?: string | null }) {
  return (
    <span
      className={`ml-auto inline-flex items-center gap-1.5 text-xs capitalize before:size-1.5 before:rounded-full before:bg-current ${tones[status ?? ""] ?? "text-zinc-400"}`}
    >
      {status?.replaceAll("_", " ") || "Never deployed"}
    </span>
  );
}

function Actions({ name }: { name: string }) {
  const { send, locked } = use(Chat)!;
  return (
    <div className={actions}>
      <button
        className={action}
        disabled={locked}
        onClick={() => send(`Show deployment history for ${name}`)}
      >
        <HistoryIcon /> History
      </button>
      <button
        className={action}
        disabled={locked}
        onClick={() => send(`Check status of ${name}`)}
      >
        <RefreshCw /> Check status
      </button>
      <ReleaseForm initial={name} />
    </div>
  );
}

function ReleaseForm({
  initial,
  draft,
}: {
  initial?: string;
  draft?: { version: string; retry: boolean };
}) {
  const { services, locked, send } = use(Chat)!;
  const [expanded, setExpanded] = useState(!!draft);
  const [name, setName] = useState(initial ?? "");
  const [version, setVersion] = useState(draft?.version ?? "");
  const [retry, setRetry] = useState(draft?.retry ?? false);
  if (!expanded)
    return (
      <button
        className={action}
        disabled={locked}
        onClick={() => setExpanded(true)}
      >
        <Rocket /> {retry ? "Retry a version" : "Deploy a version"}{" "}
        <ChevronRight />
      </button>
    );
  return (
    <form
      className="grid w-full grid-cols-1 gap-3 text-left text-xs text-zinc-300 sm:grid-cols-2 [&_label]:min-w-0"
      onSubmit={(e) => {
        e.preventDefault();
        send(`${retry ? "retry" : "deploy"} ${name} ${version}`);
        setExpanded(false);
      }}
    >
      <label>
        Service
        <select
          className={field}
          required
          name="name"
          value={name}
          onChange={(e) => setName(e.target.value)}
        >
          {!initial && (
            <option value="" disabled>
              Choose a service
            </option>
          )}
          {Array.from(
            new Set([
              ...(initial ? [initial] : []),
              ...services.map((s) => s.name),
            ]),
          ).map((name) => (
            <option key={name}>{name}</option>
          ))}
        </select>
      </label>
      <label>
        Version
        <input
          className={field}
          required
          name="version"
          value={version}
          onChange={(e) => setVersion(e.target.value)}
          placeholder="v1.0.0"
          pattern="v[0-9]+[.][0-9]+[.][0-9]+"
          title="Use vX.Y.Z"
        />
      </label>
      <label className="col-span-full flex items-center gap-2 accent-violet-400">
        <input
          type="checkbox"
          checked={retry}
          onChange={(e) => setRetry(e.target.checked)}
        />{" "}
        Start a fresh retry
      </label>
      <button
        className={action}
        type="button"
        onClick={() => setExpanded(false)}
      >
        Back
      </button>
      <button className={primary} disabled={locked}>
        Review {retry ? "retry" : "deploy"} <ArrowRight />
      </button>
    </form>
  );
}

const Welcome = defineComponent({
  name: "Welcome",
  description: "Start a service query or prepare a release.",
  props: z.object({}),
  component: function WelcomeView() {
    const { services, selected, send, locked } = use(Chat)!;
    return (
      <div className="mx-auto mt-[clamp(12px,10dvh,90px)] w-full max-w-md bg-[radial-gradient(ellipse_closest-side_at_50%_20%,#8b5cf626,transparent)] text-center">
        <Sparkles
          className="mx-auto size-12! text-violet-300"
          aria-hidden="true"
        />
        <h3 className="mt-4 mb-8 text-2xl font-semibold tracking-tight sm:text-3xl">
          What can I help you ship?
        </h3>
        <div className="grid grid-cols-1 gap-2.5 [&>button]:justify-start [&>button]:gap-3 [&>button]:rounded-2xl [&>button]:p-4 [&>button]:text-left [&>button]:text-sm [&>button>svg:first-child]:text-violet-300 [&>button>svg:last-child]:ml-auto">
          <button
            className={action}
            disabled={locked}
            onClick={() =>
              send("Show all services and their deployment status")
            }
          >
            <Boxes /> Service overview <ChevronRight />
          </button>
          {selected && (
            <button
              className={action}
              disabled={locked}
              onClick={() =>
                send(`Show deployment history for ${selected.name}`)
              }
            >
              <HistoryIcon /> Deployment history{" "}
              <span className="truncate text-xs text-zinc-400">
                {selected.name}
              </span>
              <ChevronRight />
            </button>
          )}
          {!!services.length && <ReleaseForm initial={selected?.name} />}
        </div>
      </div>
    );
  },
});

const Question = defineComponent({
  name: "Question",
  description: "User message.",
  props: z.object({}),
  component: function QuestionView() {
    return (
      <p className="max-w-[88%] justify-self-end rounded-2xl rounded-br-sm bg-violet-400/20 px-4 py-2.5 whitespace-pre-wrap">
        {use(Chat)!.turn?.message}
      </p>
    );
  },
});
const Reply = defineComponent({
  name: "Reply",
  description: "Agent explanation, including answers without tools.",
  props: z.object({}),
  component: function ReplyView() {
    const reply = use(Chat)!.turn?.answer?.reply;
    return (
      <div className="space-y-2 overflow-x-auto leading-7 text-zinc-200 [&_a]:text-violet-300 [&_a]:underline [&_li]:ml-5 [&_ol]:list-decimal [&_ul]:list-disc [&_td]:border [&_td]:border-white/15 [&_td]:p-2 [&_th]:p-2">
        <Markdown
          remarkPlugins={[remarkGfm]}
          skipHtml
          disallowedElements={["img"]}
        >
          {reply}
        </Markdown>
      </div>
    );
  },
});

const Thinking = defineComponent({
  name: "Thinking",
  description: "Waiting for the agent.",
  props: z.object({}),
  component: () => (
    <div role="status" className="flex items-center gap-2 text-zinc-400">
      <Sparkles className="text-violet-300 motion-safe:animate-pulse" />{" "}
      Thinking…
    </div>
  ),
});

const Failure = defineComponent({
  name: "Failure",
  description: "Recover from a chat request failure.",
  props: z.object({}),
  component: function FailureView() {
    const { turn, locked, send } = use(Chat)!;
    return (
      <div
        className="flex flex-wrap items-center gap-2 rounded-xl border border-orange-400/30 bg-orange-400/5 p-4 text-orange-200"
        role="alert"
      >
        <CircleAlert /> {turn?.error}
        {turn?.reload ? (
          <button className={action} onClick={() => window.location.reload()}>
            Reload dashboard
          </button>
        ) : (
          turn?.message && (
            <button
              className={action}
              disabled={locked}
              onClick={() => send(turn.message!)}
            >
              Try again
            </button>
          )
        )}
      </div>
    );
  },
});

const Approval = defineComponent({
  name: "Approval",
  description: "Review a server-issued deployment decision.",
  props: z.object({}),
  component: function ApprovalView() {
    const { turn, busy, resend, decide } = use(Chat)!;
    const card = turn?.answer?.pending_confirmation;
    if (!card) return null;
    const label = card.retry ? "retry" : "deploy";
    return (
      <section className="rounded-2xl border border-violet-300/40 bg-linear-to-br from-violet-400/15 to-zinc-900 p-4 sm:p-5 [&>p]:mt-3 [&>p]:text-zinc-300">
        {turn.recovered && (
          <p role="status" className="mb-3 text-sm text-amber-200">
            An earlier request is waiting for your decision. Review its details
            before continuing.
          </p>
        )}
        <h4 className={heading}>
          <ShieldCheck /> {card.retry ? "Review retry" : "Review deployment"}
        </h4>
        <div className={`${line} justify-between border-b`}>
          <strong>{card.name}</strong>
          <code>{card.version}</code>
        </div>
        {turn.decision ? (
          <p>
            {
              {
                approve: "Approved",
                reject: "Cancelled",
                closed: "Confirmation closed",
              }[turn.decision]
            }
          </p>
        ) : (
          <>
            <p>
              {card.retry
                ? "This starts a new attempt for the same tag, even if you deployed it before."
                : "A new release runs as a canary first. A repeated request returns the original attempt."}
            </p>
            {resend ? (
              <div role="alert" className={actions}>
                No response received.
                <button
                  className={action}
                  disabled={busy}
                  onClick={() => decide(resend)}
                >
                  {resend === "approve"
                    ? "Resend approval"
                    : "Resend cancellation"}
                </button>
              </div>
            ) : (
              <div className={actions}>
                <button
                  className={primary}
                  disabled={busy}
                  onClick={() => decide("approve")}
                >
                  {busy ? "Submitting…" : `Confirm ${label}`}
                </button>
                <button
                  className={action}
                  disabled={busy}
                  onClick={() => decide("reject")}
                >
                  Cancel
                </button>
              </div>
            )}
          </>
        )}
      </section>
    );
  },
});

// OpenUI associates each schema instance with a single component.
const toolProps = () => z.object({ index: z.number().int().nonnegative() });
function useCall(index: number) {
  return use(Chat)!.turn!.answer!.tool_calls[index];
}

function ToolDetails({ index }: { index: number }) {
  const call = useCall(index);
  return (
    <details>
      <summary className="mt-3 cursor-pointer text-xs text-violet-300">
        {call.name} · View details
      </summary>
      <pre>
        {JSON.stringify({ args: call.args, result: call.result }, null, 2)}
      </pre>
    </details>
  );
}

const Details = defineComponent({
  name: "Details",
  description: "Inspect a tool result.",
  props: toolProps(),
  component: ({ props }) => <ToolDetails {...props} />,
});

const Draft = defineComponent({
  name: "Draft",
  description: "Collect missing details before requesting confirmation.",
  props: toolProps(),
  component: function DraftView({ props }) {
    const { services } = use(Chat)!;
    const { args } = useCall(props.index);
    const initial = services.find((s) => s.name === args.name)?.name;
    return (
      <section className={panel}>
        <h4 className={heading}>
          <Rocket /> Prepare a release
        </h4>
        {services.length ? (
          <ReleaseForm
            initial={initial}
            draft={{
              version: typeof args.version === "string" ? args.version : "",
              retry: args.retry === true,
            }}
          />
        ) : (
          <p>Register a service on the dashboard first.</p>
        )}
      </section>
    );
  },
});

const Fleet = defineComponent({
  name: "Fleet",
  description: "Filter service status and drill into a single service.",
  props: toolProps(),
  component: function FleetView({ props }) {
    const call = useCall(props.index);
    const { locked, send } = use(Chat)!;
    const [filter, setFilter] = useState("");
    const parsed = z.array(service).safeParse(call.result);
    if (!parsed.success) return <ToolDetails {...props} />;
    const rows = parsed.data;
    const healthy = rows.filter((s) => s.latest_status === "healthy").length;
    const visible = rows.filter(
      (s) => !filter || (s.latest_status || "unreleased") === filter,
    );
    return (
      <section className={panel}>
        <h4 className={heading}>
          <Boxes /> Services{" "}
          <span>
            {healthy} of {rows.length} healthy
          </span>
        </h4>
        {!rows.length ? (
          <p>No services registered.</p>
        ) : (
          <>
            <div
              className="flex h-1.5 gap-0.5 overflow-hidden rounded-full"
              aria-hidden="true"
            >
              {rows.map((s) => (
                <i
                  key={s.name}
                  className={`flex-1 bg-current ${tones[s.latest_status ?? ""] ?? "text-zinc-500"}`}
                />
              ))}
            </div>
            <div className="my-3 flex flex-wrap gap-2">
              {[
                "",
                ...new Set(rows.map((s) => s.latest_status || "unreleased")),
              ].map((status) => (
                <button
                  className="rounded-full border border-white/10 px-2.5 py-1 text-xs capitalize aria-pressed:border-violet-300/60 aria-pressed:bg-violet-300/20"
                  key={status}
                  aria-pressed={filter === status}
                  onClick={() => setFilter(status)}
                >
                  {status.replaceAll("_", " ") || "All"}
                </button>
              ))}
            </div>
            {visible.map((s) => (
              <button
                className={`${line} enabled:hover:bg-white/5`}
                key={s.name}
                disabled={locked}
                onClick={() => send(`Check status of ${s.name}`)}
              >
                <strong>{s.name}</strong>
                <code>{s.latest_version}</code>
                <Badge status={s.latest_status} />
                <ChevronRight />
              </button>
            ))}
            <div className={actions}>
              <button
                className={action}
                disabled={locked}
                onClick={() => send("Refresh the status of all services")}
              >
                <RefreshCw /> Refresh
              </button>
            </div>
          </>
        )}
      </section>
    );
  },
});

const Snapshot = defineComponent({
  name: "Snapshot",
  description: "Latest attempt for a service.",
  props: toolProps(),
  component: function SnapshotView({ props }) {
    const row = service.safeParse(useCall(props.index).result);
    if (!row.success) return <ToolDetails {...props} />;
    const s = row.data;
    return (
      <section className={panel}>
        <h4 className={heading}>
          <Layers /> {s.name} <span>{s.owner_team}</span>
        </h4>
        <div className={line}>
          Latest attempt <code>{s.latest_version}</code>
          <Badge status={s.latest_status} />
        </div>
        <Actions name={s.name} />
      </section>
    );
  },
});

const History = defineComponent({
  name: "History",
  description: "A timeline of deployment attempts.",
  props: toolProps(),
  component: function HistoryView({ props }) {
    const call = useCall(props.index);
    const { locked, send } = use(Chat)!;
    const name = String(call.args.name);
    const rows = z.array(attempt).safeParse(call.result);
    if (!rows.success) return <ToolDetails {...props} />;
    return (
      <section className={panel}>
        <h4 className={heading}>
          <HistoryIcon /> Deployment history <span>{name}</span>
        </h4>
        {!rows.data.length && <p>No deployments yet.</p>}
        {rows.data.map((row) => (
          <div className={line} key={row.id}>
            <div>
              <strong>{row.version}</strong>
              <small className="block text-xs text-zinc-400">
                #{row.id} · {row.deployed_by} ·{" "}
                {new Date(row.deployed_at).toLocaleString()}
              </small>
            </div>
            <Badge status={row.status} />
            {row.status === "failed" && (
              <button
                className={action}
                disabled={locked}
                aria-label={`Retry ${name} ${row.version}`}
                onClick={() => send(`retry ${name} ${row.version}`)}
              >
                <RotateCcw /> Retry
              </button>
            )}
          </div>
        ))}
        <Actions name={name} />
      </section>
    );
  },
});

const Rollout = defineComponent({
  name: "Rollout",
  description: "Submission result for the confirmed service and tag.",
  props: toolProps(),
  component: function RolloutView({ props }) {
    const { args, result } = useCall(props.index);
    const status =
      typeof result === "string" && /^status=([a-z_]+)/.exec(result)?.[1];
    if (!status) return <ToolDetails {...props} />;
    const name = String(args.name);
    return (
      <section className={panel}>
        <h4 className={heading}>
          <Rocket /> {name} <span>{String(args.version)}</span>
        </h4>
        <div className={line}>
          Submission <Badge status={status} />
        </div>
        <Actions name={name} />
        <ToolDetails {...props} />
      </section>
    );
  },
});

const blocks = [
  Welcome,
  Question,
  Reply,
  Draft,
  Fleet,
  Snapshot,
  History,
  Rollout,
  Approval,
  Thinking,
  Failure,
  Details,
] as const;
const Stack = defineComponent({
  name: "Stack",
  description: "An ordered collection of Ask Forge blocks.",
  props: z.object({
    items: z.array(z.union(blocks.map((block) => block.ref))),
  }),
  component: ({ props, renderNode }) => (
    <div className="grid min-w-0 grid-cols-1 gap-3.5 wrap-anywhere [&_svg]:size-4 [&_svg]:shrink-0 [&_code]:font-mono [&_code]:text-[13px] [&_code]:text-violet-200 [&_pre]:max-h-64 [&_pre]:overflow-auto [&_pre]:rounded-lg [&_pre]:bg-black/25 [&_pre]:p-3 [&_pre]:text-xs">
      {renderNode(props.items)}
    </div>
  ),
});
const library = createLibrary({
  root: "Stack",
  components: [Stack, ...blocks],
});

export default function Surface({
  turn,
  thinking,
}: {
  turn?: Turn;
  thinking?: boolean;
}) {
  const chat = use(Chat)!;
  const program = turn
    ? answerProgram(turn)
    : thinking
      ? "root = Stack([Thinking()])"
      : "root = Stack([Welcome()])";
  return (
    <Chat.Provider value={{ ...chat, turn }}>
      <Renderer library={library} response={program} isStreaming={false} />
    </Chat.Provider>
  );
}
