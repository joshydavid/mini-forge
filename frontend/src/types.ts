export type DeploymentStatus = "healthy" | "deploying" | "queued" | "failed" | "rolled_back" | "rollback_failed";

export interface Service {
  id: number;
  name: string;
  repo_url: string;
  owner_team: string;
  created_at: string;
  updated_at: string;
  latest_version?: string;
  latest_status?: DeploymentStatus;
}

export interface Deployment {
  id: number;
  service_id: number;
  version: string;
  status: DeploymentStatus;
  deployed_by: string;
  deployed_at: string;
}

export interface CreateServiceInput {
  name: string;
  repo_url: string;
  owner_team: string;
}

export interface CreateDeploymentInput {
  version: string;
  deployed_by: string;
}
