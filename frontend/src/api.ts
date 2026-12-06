import type {
  CreateDeploymentInput,
  CreateServiceInput,
  Deployment,
  Service,
} from "./types";

const BASE = "/api/v1";

const headers = {
  "Content-Type": "application/json",
  "X-Team": "platform",
};

async function handle<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const text = await res.text();
    let message = text;
    try {
      const data = JSON.parse(text);
      if (data.error) message = data.error;
    } catch {
      // not JSON, keep the raw text
    }
    throw new Error(message);
  }
  return res.json() as Promise<T>;
}
export function listServices(): Promise<Service[]> {
  return fetch(`${BASE}/services`, { headers }).then((res) =>
    handle<Service[]>(res),
  );
}

export function createService(input: CreateServiceInput): Promise<Service> {
  return fetch(`${BASE}/services`, {
    method: "POST",
    headers,
    body: JSON.stringify(input),
  }).then((res) => handle<Service>(res));
}

export function listDeployments(serviceName: string): Promise<Deployment[]> {
  return fetch(`${BASE}/services/${serviceName}/deployments`, { headers }).then(
    (res) => handle<Deployment[]>(res),
  );
}

export function createDeployment(
  serviceName: string,
  input: CreateDeploymentInput,
  idempotencyKey: string,
): Promise<Deployment> {
  return fetch(`${BASE}/services/${serviceName}/deployments`, {
    method: "POST",
    headers: { ...headers, "Idempotency-Key": idempotencyKey },
    body: JSON.stringify(input),
  }).then((res) => handle<Deployment>(res));
}