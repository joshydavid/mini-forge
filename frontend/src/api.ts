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
    throw new Error(await res.text());
  }
  return res.json() as Promise<T>;
}

export function listServices(): Promise<Service[]> {
  return fetch(`${BASE}/services`, { headers }).then(handle);
}

export function createService(input: CreateServiceInput): Promise<Service> {
  return fetch(`${BASE}/services`, {
    method: "POST",
    headers,
    body: JSON.stringify(input),
  }).then(handle);
}

export function listDeployments(serviceName: string): Promise<Deployment[]> {
  return fetch(`${BASE}/services/${serviceName}/deployments`, { headers }).then(
    handle,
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
  }).then(handle);
}
