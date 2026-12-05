import { useNavigate } from "react-router-dom";

export default function Landing() {
  const navigate = useNavigate();
  const onTryNow = () => navigate("/dashboard");

  return (
    <div className="min-h-screen scroll-smooth bg-zinc-950 font-sans text-zinc-100">
      <header className="sticky top-0 z-10 border-b border-zinc-800 bg-zinc-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3 sm:px-6">
          <span className="text-xl font-semibold tracking-tight">
            <span className="text-violet-400 pr-1.5">Mini</span>Forge
          </span>
          <button
            onClick={onTryNow}
            className="cursor-pointer rounded-xl bg-violet-600 px-4 py-2 text-sm font-medium text-white hover:bg-violet-500"
          >
            Try now
          </button>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 sm:px-6">
        {/* Hero */}
        <section className="py-20 text-center sm:py-28">
          <p className="mx-auto mb-4 inline-flex items-center gap-2 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-300">
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-emerald-400" />
            </span>
            All systems normal
          </p>
          <h1 className="mx-auto max-w-3xl text-4xl font-bold tracking-tight sm:text-6xl">
            Ship services.
            <br />
            <span className="text-violet-400">Watch them stay healthy.</span>
          </h1>
          <p className="mx-auto mt-5 max-w-xl text-lg text-zinc-400">
            Mini Forge is a small internal developer platform. Register a
            service, deploy a version, and see its status. Healthy, deploying,
            or failed, all from one dashboard.
          </p>
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <button
              onClick={onTryNow}
              className="cursor-pointer rounded-xl bg-violet-600 px-6 py-3 text-sm font-medium text-white hover:bg-violet-500"
            >
              Try now
            </button>
            <button
              onClick={() =>
                document
                  .getElementById("how-it-works")
                  ?.scrollIntoView({ behavior: "smooth" })
              }
              className="cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-6 py-3 text-sm font-medium text-zinc-200 hover:bg-zinc-800"
            >
              How it works
            </button>
          </div>
        </section>

        {/* Features */}
        <section className="scroll-mt-20 pb-20">
          <h2 className="mb-6 text-center text-2xl font-bold tracking-tight">
            Features
          </h2>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-violet-500/10 text-2xl">
                📦
              </span>
              <h3 className="text-lg font-semibold">Register a service</h3>
              <p className="mt-2 text-sm leading-relaxed text-zinc-400">
                Give it a name, a repo URL, and an owner team. That&apos;s the
                whole setup. No config files to write by hand.
              </p>
            </div>
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-amber-500/10 text-2xl">
                🚀
              </span>
              <h3 className="text-lg font-semibold">Deploy a version</h3>
              <p className="mt-2 text-sm leading-relaxed text-zinc-400">
                Pick a version like v1.2.0 and hit Deploy. Mini Forge builds the
                image, rolls it out on K3s, and waits for it to go healthy.
              </p>
            </div>
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-emerald-500/10 text-2xl">
                👁️
              </span>
              <h3 className="text-lg font-semibold">Watch the status</h3>
              <p className="mt-2 text-sm leading-relaxed text-zinc-400">
                Every deployment is tracked in Postgres, cached in Redis, and
                shown live. Deploying, healthy, or failed, with history.
              </p>
            </div>
          </div>
        </section>

        {/* How it works */}
        <section id="how-it-works" className="scroll-mt-20 pb-20">
          <h2 className="mb-6 text-center text-2xl font-bold tracking-tight">
            How it works
          </h2>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-violet-500/10 text-2xl">
                1️⃣
              </span>
              <p className="text-sm font-semibold text-violet-400">Step 1</p>
              <p className="mt-3 text-base leading-relaxed text-zinc-400">
                Create a service from the dashboard. Just give it a name, repo,
                owner team.
              </p>
            </div>
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-amber-500/10 text-2xl">
                2️⃣
              </span>
              <p className="text-sm font-semibold text-violet-400">Step 2</p>
              <p className="mt-3 text-base leading-relaxed text-zinc-400">
                Deploy a version. The worker builds, imports, and rolls it out
                with Helm on K3s.
              </p>
            </div>
            <div className="flex min-h-[220px] flex-col rounded-2xl border border-zinc-800 bg-zinc-900 p-8">
              <span className="mb-4 flex h-12 w-12 shrink-0 items-center justify-center rounded-lg bg-emerald-500/10 text-2xl">
                3️⃣
              </span>
              <p className="text-sm font-semibold text-violet-400">Step 3</p>
              <p className="mt-3 text-base leading-relaxed text-zinc-400">
                Watch it flip to healthy or failed, if the rollout doesn&apos;t
                pass its health check. The old version keeps serving either way.
              </p>
            </div>
          </div>
        </section>

        {/* Dashboard preview — desktop, two-column */}
        <section className="pb-20">
          <h2 className="mb-6 text-center text-2xl font-bold tracking-tight">
            Preview
          </h2>
          <div className="overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900 shadow-2xl shadow-violet-500/10">
            {/* Browser chrome */}
            <div className="flex items-center gap-2 border-b border-zinc-800 bg-zinc-900 px-4 py-3">
              <span className="h-3 w-3 rounded-full bg-red-500/80" />
              <span className="h-3 w-3 rounded-full bg-amber-500/80" />
              <span className="h-3 w-3 rounded-full bg-emerald-500/80" />
              <span className="ml-3 rounded-lg bg-zinc-800 px-3 py-1 text-xs text-zinc-400">
                mini-forge/dashboard
              </span>
            </div>
            <div className="p-4 sm:p-6">
              {/* Dashboard header — logo + refresh button */}
              <div className="mb-4 flex items-center justify-between">
                <span className="text-xl font-semibold tracking-tight">
                  <span className="text-violet-400 pr-1.5">Mini</span>Forge
                </span>
                <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-zinc-700 bg-zinc-900 text-zinc-300">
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
                  >
                    <path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" />
                    <path d="M21 3v5h-5" />
                    <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" />
                    <path d="M8 16H3v5" />
                  </svg>
                </span>
              </div>

              {/* Status banner */}
              <div className="mb-4 flex items-center gap-3 rounded-2xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3">
                <span className="relative flex h-3 w-3 shrink-0">
                  <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-75" />
                  <span className="relative inline-flex h-3 w-3 rounded-full bg-emerald-400" />
                </span>
                <span className="text-sm font-semibold text-emerald-300">
                  All systems normal
                </span>
                <span className="ml-auto text-xs text-zinc-400">
                  4/4 services healthy
                </span>
              </div>

              {/* Stat cards */}
              <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <p className="text-xs uppercase tracking-wide text-zinc-400">
                    Services
                  </p>
                  <p className="mt-1 text-2xl font-semibold">4</p>
                </div>
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <p className="text-xs uppercase tracking-wide text-zinc-400">
                    Healthy
                  </p>
                  <p className="mt-1 text-2xl font-semibold text-emerald-400">
                    4
                  </p>
                </div>
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <p className="text-xs uppercase tracking-wide text-zinc-400">
                    Deploying
                  </p>
                  <p className="mt-1 text-2xl font-semibold text-amber-400">
                    0
                  </p>
                </div>
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <p className="text-xs uppercase tracking-wide text-zinc-400">
                    Health
                  </p>
                  <p className="mt-1 text-2xl font-semibold">100%</p>
                  <div className="mt-2 h-2 overflow-hidden rounded-full bg-zinc-800">
                    <div className="h-2 w-full rounded-full bg-emerald-500" />
                  </div>
                </div>
              </div>

              {/* Two-column layout — like the real dashboard */}
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-[320px_1fr]">
                {/* Left: new service + service list */}
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <p className="mb-3 text-sm font-medium text-zinc-300">
                    New service
                  </p>
                  <div className="mb-4 space-y-2">
                    <div className="rounded-xl border border-zinc-700 bg-zinc-800/60 px-3 py-2 text-sm text-zinc-500">
                      Service name
                    </div>
                    <div className="rounded-xl border border-zinc-700 bg-zinc-800/60 px-3 py-2 text-sm text-zinc-500">
                      Repo URL
                    </div>
                    <div className="rounded-xl bg-violet-600 px-3 py-2 text-center text-sm font-medium text-white">
                      Create service
                    </div>
                  </div>

                  <p className="mb-3 text-sm font-medium text-zinc-300">
                    Services
                  </p>
                  <div className="space-y-2">
                    <div className="rounded-xl border border-violet-500/60 bg-violet-500/10 px-3 py-3 text-sm">
                      <span className="flex items-center justify-between">
                        <span className="font-medium">checkout</span>
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs text-emerald-400 ring-1 ring-emerald-500/20">
                          <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                          healthy
                        </span>
                      </span>
                      <span className="mt-1 block text-zinc-400">v1.3.0</span>
                    </div>
                    <div className="rounded-xl border border-zinc-800 px-3 py-3 text-sm">
                      <span className="flex items-center justify-between">
                        <span className="font-medium">payment</span>
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-amber-500/10 px-2 py-0.5 text-xs text-amber-400 ring-1 ring-amber-500/20">
                          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-amber-400" />
                          deploying
                        </span>
                      </span>
                      <span className="mt-1 block text-zinc-400">v2.1.0</span>
                    </div>
                    <div className="rounded-xl border border-zinc-800 px-3 py-3 text-sm">
                      <span className="flex items-center justify-between">
                        <span className="font-medium">search</span>
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs text-emerald-400 ring-1 ring-emerald-500/20">
                          <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                          healthy
                        </span>
                      </span>
                      <span className="mt-1 block text-zinc-400">v1.0.4</span>
                    </div>
                  </div>
                </div>

                {/* Right: selected service detail */}
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900 p-4">
                  <h3 className="text-lg font-semibold tracking-tight">
                    checkout
                  </h3>
                  <p className="mb-4 text-sm text-zinc-400">
                    github.com/mini-forge/checkout · platform
                  </p>

                  <div className="mb-4 flex flex-col gap-2 sm:flex-row">
                    <div className="min-w-0 flex-1 rounded-xl border border-zinc-700 bg-zinc-800/60 px-3 py-2 text-sm text-zinc-100">
                      v1.4.0
                    </div>
                    <div className="w-full shrink-0 rounded-xl border border-zinc-700 bg-zinc-800/60 px-3 py-2 text-sm text-zinc-100 sm:w-40">
                      Joshua Ang
                    </div>
                    <div className="rounded-xl bg-violet-600 px-5 py-2 text-center text-sm font-medium text-white">
                      Deploy
                    </div>
                  </div>

                  <p className="mb-3 text-sm font-medium text-zinc-300">
                    Deployments
                  </p>
                  <div className="space-y-2">
                    <div className="flex items-center justify-between rounded-xl border border-zinc-800 bg-zinc-800/40 px-4 py-3 text-sm">
                      <span className="flex items-center gap-2">
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs text-emerald-400 ring-1 ring-emerald-500/20">
                          <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                          healthy
                        </span>
                        <span className="font-medium">v1.3.0</span>
                      </span>
                      <span className="text-zinc-400">
                        Joshua Ang · 29 Nov 2026
                      </span>
                    </div>
                    <div className="flex items-center justify-between rounded-xl border border-zinc-800 bg-zinc-800/40 px-4 py-3 text-sm">
                      <span className="flex items-center gap-2">
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-red-500/10 px-2 py-0.5 text-xs text-red-400 ring-1 ring-red-500/20">
                          <span className="h-1.5 w-1.5 rounded-full bg-red-400" />
                          failed
                        </span>
                        <span className="font-medium">v1.2.0</span>
                      </span>
                      <span className="text-zinc-400">
                        Joshua Ang · 29 Nov 2026
                      </span>
                    </div>
                    <div className="flex items-center justify-between rounded-xl border border-zinc-800 bg-zinc-800/40 px-4 py-3 text-sm">
                      <span className="flex items-center gap-2">
                        <span className="inline-flex items-center gap-1.5 rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs text-emerald-400 ring-1 ring-emerald-500/20">
                          <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                          healthy
                        </span>
                        <span className="font-medium">v1.1.0</span>
                      </span>
                      <span className="text-zinc-400">
                        Joshua Ang · 29 Nov 2026
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Final CTA */}
        <section className="pb-20 text-center">
          <div className="rounded-2xl border border-zinc-800 bg-zinc-900 px-6 py-10">
            <h2 className="text-2xl font-bold tracking-tight">
              Ready to deploy something?
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm text-zinc-400">
              No account, no sign-up. Open the dashboard and deploy your first
              version.
            </p>
            <button
              onClick={onTryNow}
              className="mt-6 cursor-pointer rounded-xl bg-violet-600 px-6 py-3 text-sm font-medium text-white hover:bg-violet-500"
            >
              Try now
            </button>
          </div>
        </section>
      </main>
    </div>
  );
}
