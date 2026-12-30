import assert from "node:assert/strict";
import { $ } from "bun";

const chart = "backend/charts/service";
const image = "localhost:5000/platform/checkout";
const values = Bun.YAML.parse(await Bun.file(`${chart}/values.yaml`).text());
for (const key of ["name", "image", "tag", "replicas", "port"]) {
  assert(values[key] != null, `Missing chart default for ${key}`);
}

async function render(name, tag, replicas) {
  const params = `name=${name},image=${image},tag=${tag},replicas=${replicas}`;
  const yaml = await $`helm template ${name} ${chart} --set ${params}`.text();
  const objects = Bun.YAML.parse(yaml);
  const deployment = objects.find((obj) => obj.kind === "Deployment");
  const service = objects.find((obj) => obj.kind === "Service");
  assert.equal(deployment.metadata.name, name);
  assert.equal(service.metadata.name, name);
  assert.equal(deployment.spec.replicas, replicas);
  const pod = deployment.spec.template;
  const container = pod.spec.containers[0];
  assert.equal(container.image, `${image}:${tag}`);
  assert.equal(container.imagePullPolicy, "IfNotPresent");
  assert.equal(container.readinessProbe.httpGet.port, values.port);
  assert.equal(service.spec.ports[0].targetPort, values.port);
  assert.equal(service.spec.selector.app, name);
  assert.equal(pod.metadata.labels.app, name);
  assert.equal(deployment.spec.selector.matchLabels.app, name);
}

await render("checkout", "v1.0.0", 2);
await render("checkout-canary", "v1.0.1", 1);
