import { useEffect, useState } from "react";
import type { SubmitEvent, SyntheticEvent } from "react";
import {
  createDeployment,
  createService,
  listDeployments,
  listServices,
} from "./api";
import type { Deployment, DeploymentStatus, Service } from "./types";
import { Link } from "react-router-dom";
import AskForge from "./AskForge";

const DEPLOYMENTS_PER_PAGE = 5;

function statusPill(status: DeploymentStatus | undefined): string {
  if (status === "healthy")
    return "bg-emerald-500/10 text-emerald-400 ring-emerald-500/20";
  if (status === "deploying")
    return "bg-amber-500/10 text-amber-400 ring-amber-500/20";
  if (status === "queued")
    return "bg-sky-500/10 text-sky-400 ring-sky-500/20";
  if (status === "rolled_back") return "bg-amber-500/10 text-amber-400 ring-amber-500/20";
  if (status === "failed" || status === "rollback_failed") return "bg-red-500/10 text-red-400 ring-red-500/20";
  return "bg-zinc-500/10 text-zinc-400 ring-zinc-500/20";
}

function statusDot(status: DeploymentStatus | undefined): string {
  if (status === "healthy") return "bg-emerald-400";
  if (status === "deploying") return "bg-amber-400 animate-pulse";
  if (status === "queued") return "bg-sky-400 animate-pulse";
  if (status === "rolled_back") return "bg-amber-400";
  if (status === "failed" || status === "rollback_failed") return "bg-red-400";
  return "bg-zinc-500";
}

function getPaginationItems(
  current: number,
  total: number,
): Array<number | "ellipsis"> {
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }
  if (current <= 4) {
    return [1, 2, 3, 4, 5, "ellipsis", total];
  }
  if (current >= total - 3) {
    return [1, "ellipsis", total - 4, total - 3, total - 2, total - 1, total];
  }
  return [1, "ellipsis", current - 1, current, current + 1, "ellipsis", total];
}

const inputClass =
  "rounded-xl border border-zinc-700 bg-zinc-800/60 px-3 py-2 text-sm text-zinc-100 placeholder-zinc-500 focus:border-violet-500 focus:outline-none focus:ring-2 focus:ring-violet-500/40";

export default function Dashboard() {
  const [services, setServices] = useState<Service[]>([]);
  const [selected, setSelected] = useState<Service | null>(null);
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [deployPage, setDeployPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [name, setName] = useState("");
  const [repoUrl, setRepoUrl] = useState("");
  const [ownerTeam, setOwnerTeam] = useState("platform");

  const [version, setVersion] = useState("");
  const [deployedBy, setDeployedBy] = useState("Joshua Ang");
  const [retry, setRetry] = useState<{
    key: string;
    service: string;
    version: string;
    deployedBy: string;
  }>();
  const [isDeploying, setIsDeploying] = useState(false);
  const [isRefreshing, setIsRefreshing] = useState(false);

  // Banner is derived from live data, not a one-time notice:
  // it shows only while a deployment is actually queued,
  // and disappears on the next refresh once it is healthy.
  const hasQueued = deployments.some((d) => d.status === "queued");

  const [refresh, setRefresh] = useState(0);
  const active = services.some(
    (s) => s.latest_status === "deploying" || s.latest_status === "queued",
  );

  function loadServices() {
    setIsRefreshing(true);
    setRefresh((n) => n + 1);
  }

  useEffect(() => {
    let ignore = false;
    const started = performance.now();
    let spinnerTimer: number | undefined;
    listServices()
      .then((data) => {
        if (ignore) return;
        setServices(data);
        setSelected((current) =>
          data.find((s) => s.id === current?.id) ?? data[0] ?? null,
        );
      })
      .catch((e: unknown) => {
        if (!ignore) setError(e instanceof Error ? e.message : "Failed to load services");
      })
      .finally(() => {
        if (ignore) return;
        setLoading(false);
        // Show a full rotation even when Redis answers within a single frame.
        const remaining = 500 - (performance.now() - started);
        if (refresh > 0 && remaining > 0) {
          spinnerTimer = window.setTimeout(() => setIsRefreshing(false), remaining);
        } else {
          setIsRefreshing(false);
        }
      });
    return () => {
      ignore = true;
      window.clearTimeout(spinnerTimer);
    };
  }, [refresh]);

  useEffect(() => {
    if (!active || isRefreshing) return;
    const timer = window.setTimeout(loadServices, 5000);
    return () => window.clearTimeout(timer);
  }, [active, isRefreshing, services]);

  useEffect(() => {
    if (!selected) return;
    let ignore = false;
    listDeployments(selected.name)
      .then((rows) => {
        if (!ignore) setDeployments(rows);
      })
      .catch((e: unknown) => {
        if (!ignore) setError(e instanceof Error ? e.message : "Failed to load deployments");
      });
    return () => { ignore = true; };
  }, [selected]);

  function selectService(service: Service) {
    if (service.id === selected?.id) return;
    setDeployments([]);
    setDeployPage(1);
    setSelected(service);
    setRetry(undefined);
  }

  async function handleCreateService(e: SubmitEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError("Service name is required.");
      return;
    }
    if (!ownerTeam.trim()) {
      setError("Owner team is required.");
      return;
    }
    try {
      const created = await createService({
        name,
        repo_url: repoUrl,
        owner_team: ownerTeam,
      });
      setName("");
      setRepoUrl("");
      selectService(created);
      loadServices();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to create service");
    }
  }

  async function handleDeploy(e: SyntheticEvent, retryKey?: string) {
    e.preventDefault();
    if (!selected) return;
    setError("");
    if (!version.trim()) {
      setError("Version is required, e.g. v1.2.0.");
      return;
    }
    if (!deployedBy.trim()) {
      setError("Deployed by is required.");
      return;
    }
    setIsDeploying(true);
    const started = Date.now();
    const key =
      retryKey ??
      `deploy-${selected.name}-${version}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
    setRetry(undefined);
    try {
      await createDeployment(
        selected.name,
        { version, deployed_by: deployedBy },
        key,
      );
      setVersion("");
      loadServices();
      setDeployPage(1);
    } catch (err) {
      setRetry({ key, service: selected.name, version, deployedBy });
      setError(err instanceof Error ? err.message : "Failed to deploy");
    } finally {
      const elapsed = Date.now() - started;
      if (elapsed < 500) await new Promise((r) => setTimeout(r, 500 - elapsed));
      setIsDeploying(false);
    }
  }

  const healthy = services.filter((s) => s.latest_status === "healthy" || s.latest_status === "rolled_back").length;
  const deploying = services.filter(
    (s) => s.latest_status === "deploying" || s.latest_status === "queued",
  ).length;
  const failed = services.filter((s) => s.latest_status === "failed" || s.latest_status === "rollback_failed").length;
  const healthPct = services.length
    ? Math.round((healthy / services.length) * 100)
    : 0;

  const systemStatus =
    services.length === 0
      ? "none"
      : failed > 0
        ? "degraded"
        : deploying > 0
          ? "deploying"
          : "normal";

  const totalDeployPages = Math.max(
    1,
    Math.ceil(deployments.length / DEPLOYMENTS_PER_PAGE),
  );
  const pagedDeployments = deployments.slice(
    (deployPage - 1) * DEPLOYMENTS_PER_PAGE,
    deployPage * DEPLOYMENTS_PER_PAGE,
  );

  return (
    <div className="min-h-screen bg-[radial-gradient(ellipse_at_top_left,rgba(124,58,237,0.16),transparent_55%),radial-gradient(ellipse_at_bottom_right,rgba(34,211,238,0.07),transparent_50%)] bg-zinc-950 font-sans text-zinc-100">
      <header className="sticky top-2 z-10 px-4 pt-4">
        <div className="mx-auto flex max-w-6xl items-center justify-between rounded-full border border-white/10 bg-white/[0.06] px-5 py-2.5 shadow-[inset_0_1px_0_rgba(255,255,255,0.12),0_18px_44px_-18px_rgba(0,0,0,0.85)] backdrop-blur-2xl backdrop-saturate-150">
          <Link
            to="/"
            className="cursor-pointer text-xl font-semibold tracking-tight"
          >
            <span className="bg-gradient-to-r from-violet-300 via-cyan-300 to-pink-300 bg-clip-text pr-1.5 text-transparent">Mini</span>Forge
          </Link>

          <button
            onClick={loadServices}
            disabled={isRefreshing}
            aria-busy={isRefreshing}
            aria-label="Refresh"
            title="Refresh"
            className="flex h-10 w-10 shrink-0 cursor-pointer items-center justify-center rounded-full border border-white/10 bg-white/5 text-zinc-300 hover:bg-white/10 hover:text-white disabled:cursor-not-allowed disabled:opacity-60"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              width="20"
              height="20"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className={isRefreshing ? "motion-safe:animate-[spin_500ms_linear_infinite]" : ""}
            >
              <path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" />
              <path d="M21 3v5h-5" />
              <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" />
              <path d="M8 16H3v5" />
            </svg>
          </button>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 py-8">
        {!loading && systemStatus !== "none" && (
          <div
            className="mb-6 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-2xl border border-white/5 bg-white/[0.03] px-4 py-3 shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur"
          >
            <span className="relative flex h-3 w-3 shrink-0">
              <span
                className={`absolute inline-flex h-full w-full animate-ping rounded-full opacity-75 ${
                  systemStatus === "normal"
                    ? "bg-emerald-400"
                    : systemStatus === "deploying"
                      ? "bg-amber-400"
                      : "bg-red-400"
                }`}
              />
              <span
                className={`relative inline-flex h-3 w-3 rounded-full ${
                  systemStatus === "normal"
                    ? "bg-emerald-400"
                    : systemStatus === "deploying"
                      ? "bg-amber-400"
                      : "bg-red-400"
                }`}
              />
            </span>
            <span
              className={`text-sm font-semibold ${
                systemStatus === "normal"
                  ? "text-emerald-300"
                  : systemStatus === "deploying"
                    ? "text-amber-300"
                    : "text-red-300"
              }`}
            >
              {systemStatus === "normal" && "All systems normal"}
              {systemStatus === "deploying" &&
                `${deploying} service${deploying === 1 ? "" : "s"} deploying`}
              {systemStatus === "degraded" &&
                `${failed} service${failed === 1 ? "" : "s"} degraded`}
            </span>
            <span className="ml-auto text-xs text-zinc-400">
              {healthy}/{services.length} services healthy
            </span>
          </div>
        )}

        <div className="mb-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
          <div className="rounded-2xl border border-white/5 bg-white/[0.03] shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur p-4">
            <div className="flex items-center justify-between">
              <p className="text-xs uppercase tracking-wide text-zinc-400">
                Services
              </p>
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-violet-500/10 text-violet-400">
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  width="18"
                  height="18"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z" />
                  <path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65" />
                  <path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65" />
                </svg>
              </span>
            </div>
            <p className="mt-1 text-2xl font-semibold">{services.length}</p>
          </div>

          <div className="rounded-2xl border border-white/5 bg-white/[0.03] shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur p-4">
            <div className="flex items-center justify-between">
              <p className="text-xs uppercase tracking-wide text-zinc-400">
                Healthy
              </p>
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-400">
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  width="18"
                  height="18"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <circle cx="12" cy="12" r="10" />
                  <path d="m9 12 2 2 4-4" />
                </svg>
              </span>
            </div>
            <p className="mt-1 text-2xl font-semibold text-emerald-400">
              {healthy}
            </p>
            <p className="text-xs text-zinc-400">{healthPct}% of services</p>
          </div>

          <div className="rounded-2xl border border-white/5 bg-white/[0.03] shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur p-4">
            <div className="flex items-center justify-between">
              <p className="text-xs uppercase tracking-wide text-zinc-400">
                Deploying
              </p>
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-amber-500/10 text-amber-400">
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  width="18"
                  height="18"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09z" />
                  <path d="m12 15-3-3a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.35 22.35 0 0 1-4 2z" />
                  <path d="M9 12H4s.55-3.03 2-4c1.62-1.08 5 0 5 0" />
                  <path d="M12 15v5s3.03-.55 4-2c1.08-1.62 0-5 0-5" />
                </svg>
              </span>
            </div>
            <p className="mt-1 text-2xl font-semibold text-amber-400">
              {deploying}
            </p>
          </div>

          <div className="rounded-2xl border border-white/5 bg-white/[0.03] shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur p-4">
            <div className="flex items-center justify-between">
              <p className="text-xs uppercase tracking-wide text-zinc-400">
                Health
              </p>
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-400">
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  width="18"
                  height="18"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d="M22 12h-4l-3 9L9 3l-3 9H2" />
                </svg>
              </span>
            </div>
            <p className="mt-1 text-2xl font-semibold">{healthPct}%</p>
            <div className="mt-2 h-2 overflow-hidden rounded-full bg-zinc-800">
              <div
                className="h-2 rounded-full bg-emerald-500"
                style={{ width: `${healthPct}%` }}
              />
            </div>
          </div>
        </div>

        {hasQueued && (
          <div className="mb-4 rounded-2xl border border-sky-500/30 bg-sky-500/10 px-4 py-3 text-sm text-sky-300">
            Queued — waiting for the current deployment to finish
          </div>
        )}

        {error && (
          <div className="mb-4 flex items-start gap-2 rounded-2xl border border-red-500/30 bg-red-500/10 px-4 py-3 text-sm text-red-300">
            <svg
              xmlns="http://www.w3.org/2000/svg"
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="mt-0.5 shrink-0 text-red-400"
            >
              <circle cx="12" cy="12" r="10" />
              <line x1="12" x2="12" y1="8" y2="12" />
              <line x1="12" x2="12.01" y1="16" y2="16" />
            </svg>
            <span className="min-w-0 break-words">
              {error}
              {retry && retry.service === selected?.name && retry.version === version && retry.deployedBy === deployedBy && (
                <button
                  onClick={(e) => handleDeploy(e, retry.key)}
                  className="ml-3 cursor-pointer underline"
                >
                  Retry with same key
                </button>
              )}
            </span>
          </div>
        )}

        {loading ? (
          <p className="text-zinc-400">Loading services...</p>
        ) : (
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-[320px_1fr]">
            <section className="min-w-0 rounded-2xl border border-white/5 bg-white/[0.03] p-4 shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur sm:p-5">
              <h2 className="mb-3 text-sm font-medium text-zinc-300">
                New service
              </h2>
              <form
                onSubmit={handleCreateService}
                noValidate
                className="mb-6 space-y-2"
              >
                <input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Service name"
                  className={`${inputClass} w-full`}
                />
                <input
                  value={repoUrl}
                  onChange={(e) => setRepoUrl(e.target.value)}
                  placeholder="Repo URL"
                  className={`${inputClass} w-full`}
                />
                <input
                  value={ownerTeam}
                  onChange={(e) => setOwnerTeam(e.target.value)}
                  placeholder="Owner team"
                  className={`${inputClass} w-full`}
                />
                <button className="w-full cursor-pointer rounded-xl border border-violet-400/30 bg-violet-500/20 px-3 py-2 text-sm font-medium text-violet-100 shadow-[inset_0_1px_0_rgba(255,255,255,0.12)] backdrop-blur hover:bg-violet-500/30">
                  Create service
                </button>
              </form>

              <h2 className="mb-3 text-sm font-medium text-zinc-300">
                Services
              </h2>
              <div className="space-y-2">
                {services.map((s) => (
                  <button
                    key={s.id}
                    onClick={() => selectService(s)}
                    className={`w-full cursor-pointer rounded-xl border px-3 py-3 text-left ${
                      selected?.id === s.id
                        ? "border-violet-500/60 bg-violet-500/10"
                        : "border-zinc-800 hover:border-zinc-700 hover:bg-zinc-800/50"
                    }`}
                  >
                    <span className="flex items-center justify-between gap-2">
                      <span className="min-w-0 truncate font-medium">{s.name}</span>
                      <span
                        className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-xs ring-1 ${statusPill(s.latest_status)}`}
                      >
                        <span
                          className={`h-1.5 w-1.5 rounded-full ${statusDot(s.latest_status)}`}
                        />
                        {s.latest_status?.replaceAll("_", " ") ?? "never deployed"}
                      </span>
                    </span>
                    <span className="mt-1 block truncate text-sm text-zinc-400">
                      {s.latest_version ? s.latest_version : "no version yet"}
                    </span>
                  </button>
                ))}
                {services.length === 0 && (
                  <p className="text-sm text-zinc-400">No services yet.</p>
                )}
              </div>
            </section>

            <section className="min-w-0 rounded-2xl border border-white/5 bg-white/[0.03] p-4 shadow-[0_12px_36px_-16px_rgba(0,0,0,0.8)] backdrop-blur sm:p-5">
              {!selected ? (
                <p className="text-zinc-400">
                  Select a service to see its deployments.
                </p>
              ) : (
                <>
                  <h2 className="break-words text-lg font-semibold tracking-tight">
                    {selected.name}
                  </h2>
                  <p className="mb-5 break-words text-sm text-zinc-400">
                    {selected.repo_url} &middot; {selected.owner_team}
                  </p>

                  {selected.latest_status === "rolled_back" && (
                    <p role="status" className="mb-4 text-sm text-amber-300">
                      {selected.latest_version} failed. The previous release was restored and verified.
                    </p>
                  )}
                  {selected.latest_status === "rollback_failed" && (
                    <p role="alert" className="mb-4 text-sm text-red-300">
                      Recovery after {selected.latest_version} could not be verified. Check Helm and pod health before deploying again.
                    </p>
                  )}

                  <form
                    onSubmit={(e) => handleDeploy(e)}
                    noValidate
                    className="mb-6 flex flex-col gap-2 sm:flex-row"
                  >
                    <input
                      value={version}
                      onChange={(e) => setVersion(e.target.value)}
                      placeholder="Version, e.g. v1.2.0"
                      className={`${inputClass} min-w-0 flex-1`}
                    />
                    <input
                      value={deployedBy}
                      onChange={(e) => setDeployedBy(e.target.value)}
                      placeholder="Deployed by"
                      className={`${inputClass} w-full shrink-0 sm:w-40`}
                    />
                    <button
                      disabled={isDeploying}
                      className="flex cursor-pointer items-center justify-center gap-2 rounded-xl border border-violet-400/30 bg-violet-500/20 px-5 py-2 text-sm font-medium text-violet-100 shadow-[inset_0_1px_0_rgba(255,255,255,0.12)] backdrop-blur hover:bg-violet-500/30 disabled:cursor-not-allowed disabled:opacity-60"
                    >
                      {isDeploying ? (
                        <>
                          <svg
                            className="h-4 w-4 animate-spin"
                            viewBox="0 0 24 24"
                            fill="none"
                          >
                            <circle
                              cx="12"
                              cy="12"
                              r="10"
                              stroke="currentColor"
                              strokeWidth="4"
                              className="opacity-25"
                            />
                            <path
                              fill="currentColor"
                              className="opacity-75"
                              d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"
                            />
                          </svg>
                          Deploying…
                        </>
                      ) : (
                        "Deploy"
                      )}
                    </button>
                  </form>

                  <h3 className="mb-3 text-sm font-medium text-zinc-300">
                    Deployments
                  </h3>

                  <div className="space-y-2">
                    {pagedDeployments.map((d) => (
                      <div
                        key={d.id}
                        className="flex flex-col gap-2 rounded-xl border border-zinc-800 bg-zinc-800/40 px-4 py-3 text-sm sm:flex-row sm:items-center sm:justify-between"
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <span
                            className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-xs ring-1 ${statusPill(d.status)}`}
                          >
                            <span
                              className={`h-1.5 w-1.5 rounded-full ${statusDot(d.status)}`}
                            />
                            {d.status.replaceAll("_", " ")}
                          </span>
                          <span className="truncate font-medium">{d.version}</span>
                        </span>
                        <span className="min-w-0 break-words text-xs text-zinc-400 sm:text-sm">
                          {d.deployed_by} &middot;{" "}
                          {new Date(d.deployed_at).toLocaleString(undefined, {
                            month: "short",
                            day: "numeric",
                            hour: "numeric",
                            minute: "2-digit",
                          })}
                        </span>
                      </div>
                    ))}
                    {deployments.length === 0 && (
                      <p className="text-sm text-zinc-400">
                        No deployments yet.
                      </p>
                    )}
                  </div>

                  {deployments.length > DEPLOYMENTS_PER_PAGE && (
                    <div className="mt-8 flex items-center justify-between gap-2 text-xs">
                      <button
                        onClick={() => setDeployPage((p) => Math.max(1, p - 1))}
                        disabled={deployPage === 1}
                        aria-label="Previous page"
                        className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-white/10 bg-white/5 text-zinc-200 backdrop-blur hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <svg
                          xmlns="http://www.w3.org/2000/svg"
                          width="14"
                          height="14"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="2"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        >
                          <path d="m15 18-6-6 6-6" />
                        </svg>
                      </button>

                      <div className="flex min-w-0 flex-wrap items-center justify-center gap-1">
                        {getPaginationItems(deployPage, totalDeployPages).map(
                          (item, idx) =>
                            item === "ellipsis" ? (
                              <span
                                key={`ellipsis-${idx}`}
                                aria-hidden="true"
                                className="px-1 text-zinc-500 select-none"
                              >
                                …
                              </span>
                            ) : (
                              <button
                                key={item}
                                onClick={() => setDeployPage(item)}
                                aria-label={`Page ${item}`}
                                aria-current={
                                  item === deployPage ? "page" : undefined
                                }
                                className={`h-7 min-w-7 cursor-pointer rounded-lg border px-1.5 text-xs font-medium ${
                                  item === deployPage
                                    ? "border-violet-400/40 bg-violet-500/25 text-violet-100 backdrop-blur"
                                    : "border-zinc-700 bg-zinc-900 text-zinc-200 hover:bg-zinc-800"
                                }`}
                              >
                                {item}
                              </button>
                            ),
                        )}
                      </div>

                      <button
                        onClick={() =>
                          setDeployPage((p) =>
                            Math.min(totalDeployPages, p + 1),
                          )
                        }
                        disabled={deployPage === totalDeployPages}
                        aria-label="Next page"
                        className="flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-white/10 bg-white/5 text-zinc-200 backdrop-blur hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <svg
                          xmlns="http://www.w3.org/2000/svg"
                          width="14"
                          height="14"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="2"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        >
                          <path d="m9 18 6-6-6-6" />
                        </svg>
                      </button>
                    </div>
                  )}
                </>
              )}
            </section>
          </div>
        )}
        <AskForge services={services} selected={selected} onDeploy={loadServices} />
      </main>
    </div>
  );
}
