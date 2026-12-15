#!/usr/bin/env node
// Security invariants for the rendered Kustomize overlays (`make k8s-validate`).
//
// Every workload, in every overlay:
//   - runs as non-root (runAsNonRoot, uid != 0), without a service-account token;
//   - drops ALL capabilities, forbids privilege escalation, uses RuntimeDefault seccomp;
//   - has a memory limit; long-running containers have readiness + liveness probes.
// Production (gcp-gke) additionally:
//   - read-only root filesystem everywhere except the allowlist below;
//   - every Ingress backend Service has a BackendConfig (health check, timeouts),
//     and the API's allows long-lived SSE streams;
//   - no self-hosted Postgres/MinIO and no inline Secrets.
// Everywhere: no Service exposes the internal metrics port.
import { execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const yaml = createRequire(path.join(root, 'package.json'))('js-yaml');

// Keycloak rebuilds its Quarkus app into /opt/keycloak at start: it cannot run
// with a read-only root. It still runs non-root, capability-free, seccomp'd.
const RO_ROOT_EXCEPTIONS = new Set(['keycloak/keycloak']);
const SSE_MIN_TIMEOUT_SEC = 600;
const METRICS_PORT = 9090;

const overlays = process.argv.slice(2).length ? process.argv.slice(2) : ['infra/k8s/overlays/local-k3d', 'infra/k8s/overlays/gcp-gke'];
const failures = [];

for (const overlay of overlays) {
  const prod = overlay.endsWith('gcp-gke');
  const docs = yaml
    .loadAll(execFileSync('kubectl', ['kustomize', path.join(root, overlay)], { encoding: 'utf8', maxBuffer: 64 << 20 }))
    .filter(Boolean);
  const fail = (what, msg) => failures.push(`${overlay}: ${what}: ${msg}`);

  for (const d of docs) {
    const pod = d.kind === 'CronJob' ? d.spec.jobTemplate.spec.template.spec : d.spec?.template?.spec;
    if (!pod) continue;
    const longRunning = d.kind === 'Deployment' || d.kind === 'StatefulSet' || d.kind === 'DaemonSet';
    const ps = pod.securityContext ?? {};
    if (pod.automountServiceAccountToken !== false) fail(`${d.kind}/${d.metadata.name}`, 'automountServiceAccountToken must be false');
    const containers = [...(pod.initContainers ?? []).map((c) => ({ ...c, init: true })), ...pod.containers];
    for (const c of containers) {
      const id = `${d.kind}/${d.metadata.name} container ${c.name}`;
      const sc = c.securityContext ?? {};
      const nonRoot = sc.runAsNonRoot ?? ps.runAsNonRoot;
      const uid = sc.runAsUser ?? ps.runAsUser;
      if (nonRoot !== true) fail(id, 'runAsNonRoot must be true');
      if (uid === 0) fail(id, 'runAsUser must not be 0');
      if (sc.allowPrivilegeEscalation !== false) fail(id, 'allowPrivilegeEscalation must be false');
      if (!(sc.capabilities?.drop ?? []).includes('ALL')) fail(id, 'capabilities.drop must include ALL');
      if (sc.capabilities?.add?.length) fail(id, `adds capabilities ${sc.capabilities.add}`);
      if (sc.privileged) fail(id, 'must not be privileged');
      if ((sc.seccompProfile?.type ?? ps.seccompProfile?.type) !== 'RuntimeDefault') fail(id, 'seccompProfile must be RuntimeDefault');
      if (!c.resources?.limits?.memory) fail(id, 'needs resources.limits.memory');
      if (longRunning && !c.init) {
        if (!c.readinessProbe) fail(id, 'needs a readinessProbe');
        if (!c.livenessProbe) fail(id, 'needs a livenessProbe');
      }
      if (prod && sc.readOnlyRootFilesystem !== true && !RO_ROOT_EXCEPTIONS.has(`${d.metadata.name}/${c.name}`)) {
        fail(id, 'readOnlyRootFilesystem must be true in production');
      }
    }
  }

  for (const s of docs.filter((d) => d.kind === 'Service')) {
    for (const p of s.spec.ports ?? []) {
      if (p.name === 'metrics' || p.port === METRICS_PORT || p.targetPort === 'metrics' || p.targetPort === METRICS_PORT) {
        fail(`Service/${s.metadata.name}`, 'must not expose the internal metrics port');
      }
    }
  }

  if (prod) {
    const services = new Map(docs.filter((d) => d.kind === 'Service').map((s) => [s.metadata.name, s]));
    const backendConfigs = new Map(docs.filter((d) => d.kind === 'BackendConfig').map((b) => [b.metadata.name, b]));
    const backends = new Set();
    for (const ing of docs.filter((d) => d.kind === 'Ingress')) {
      for (const rule of ing.spec.rules ?? []) for (const p of rule.http?.paths ?? []) backends.add(p.backend.service.name);
    }
    for (const name of backends) {
      const svc = services.get(name);
      if (!svc) {
        fail(`Ingress backend ${name}`, 'Service not found');
        continue;
      }
      let ref;
      try {
        ref = JSON.parse(svc.metadata.annotations?.['cloud.google.com/backend-config'] ?? 'null')?.default;
      } catch {
        ref = undefined;
      }
      const bc = backendConfigs.get(ref);
      if (!bc) {
        fail(`Service/${name}`, 'needs a cloud.google.com/backend-config annotation naming an existing BackendConfig');
        continue;
      }
      if (!bc.spec.healthCheck?.requestPath) fail(`BackendConfig/${ref}`, 'needs an explicit healthCheck.requestPath');
      if (name === 'folio-api' && !(bc.spec.timeoutSec >= SSE_MIN_TIMEOUT_SEC)) {
        fail(`BackendConfig/${ref}`, `timeoutSec must be >= ${SSE_MIN_TIMEOUT_SEC} for SSE scan streams`);
      }
    }
    for (const d of docs) {
      if (d.kind === 'Secret') fail(`Secret/${d.metadata.name}`, 'production must not contain inline Secrets');
      for (const c of d.spec?.template?.spec?.containers ?? []) {
        if (/^(postgres|cgr\.dev\/chainguard\/minio)/.test(c.image)) fail(`${d.kind}/${d.metadata.name}`, 'production must not self-host postgres/minio');
      }
    }
  }
}

if (failures.length) {
  for (const f of failures) console.error(`FAIL ${f}`);
  process.exit(1);
}
console.log(`ok k8s security invariants hold (${overlays.length} overlays)`);
