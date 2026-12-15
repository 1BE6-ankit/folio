# -*- mode: Python -*-
# Folio local dev loop on k3d:  `make cluster-up && make dev`  (or `tilt up`)
#
#   Web App          http://localhost:5173
#   Core API         http://localhost:8080
#   Keycloak         http://localhost:8180   (admin / admin-dev-pass)
#   MinIO S3 / UI    http://localhost:9000 / http://localhost:9001
#   PostgreSQL       localhost:5432
#   Ingress          http://localhost:8088   (k3d load balancer -> Traefik)
#
# Options:  tilt up -- --ocr-provider=mock     (offline OCR, no Ollama needed)

config.define_string('ocr-provider', usage='ollama | mock | cloud_stub')
cfg = config.parse()

allow_k8s_contexts('k3d-folio')
update_settings(k8s_upsert_timeout_secs=180)

# k3d publishes its registry via the kube-public/local-registry-hosting
# ConfigMap, so Tilt pushes to folio-registry.localhost:5050 automatically.

objects = decode_yaml_stream(kustomize('infra/k8s/overlays/local-k3d'))
ocr_provider = cfg.get('ocr-provider', '')
for o in objects:
    name = o['metadata']['name']
    if ocr_provider and o['kind'] == 'ConfigMap' and name == 'folio-ocr-config':
        o['data']['OCR_PROVIDER'] = ocr_provider
    if o['kind'] == 'Deployment' and name == 'folio-ocr':
        # Pods read envFrom only at start: stamping the provider on the pod
        # template makes `tilt args -- --ocr-provider=...` roll the Deployment.
        meta = o['spec']['template']['metadata']
        meta['annotations'] = dict(meta.get('annotations') or {}, **{'folio.dev/ocr-provider': ocr_provider or 'overlay-default'})
k8s_yaml(encode_yaml_stream(objects))

# ---------------------------------------------------------------- Go services
# Sources are synced into the container; Air rebuilds & restarts in ~1s.
# A go.mod / go.sum change triggers a full image rebuild instead.
for svc, port in [('api', 8080), ('ocr', 8090)]:
    docker_build(
        'folio-' + svc,
        context='services/' + svc,
        dockerfile='services/' + svc + '/Dockerfile.dev',
        ignore=['tmp', 'bin', '**/*_test.go'],
        live_update=[
            fall_back_on(['services/%s/go.mod' % svc, 'services/%s/go.sum' % svc]),
            sync('services/' + svc, '/src'),
        ],
    )

# ---------------------------------------------------------------- Web (Vite HMR)
docker_build(
    'folio-web',
    context='.',
    dockerfile='apps/web/Dockerfile.dev',
    only=['package.json', 'pnpm-workspace.yaml', 'pnpm-lock.yaml', 'tsconfig.base.json',
          'packages/shared', 'apps/web', 'apps/mobile/package.json'],
    ignore=['**/node_modules', '**/dist'],
    live_update=[
        fall_back_on(['pnpm-lock.yaml', 'apps/web/package.json', 'packages/shared/package.json']),
        sync('packages/shared', '/repo/packages/shared'),
        sync('apps/web', '/repo/apps/web'),
    ],
)

# ---------------------------------------------------------------- Resources
k8s_resource('postgres', port_forwards=['5432:5432'], labels=['data'])
k8s_resource('minio', port_forwards=['9000:9000', '9001:9001'], labels=['data'])
k8s_resource('minio-bucket-bootstrap', resource_deps=['minio'], labels=['data'])
k8s_resource('keycloak', port_forwards=['8180:8080'], resource_deps=['postgres'], labels=['auth'],
             links=[link('http://localhost:8180/admin/master/console/', 'Keycloak admin')])
k8s_resource('folio-ocr', port_forwards=['8090:8090'], labels=['backend'])
k8s_resource('folio-api', port_forwards=['8080:8080'],
             resource_deps=['postgres', 'minio-bucket-bootstrap', 'keycloak', 'folio-ocr'], labels=['backend'],
             links=[link('http://localhost:8080/healthz', 'API health')])
k8s_resource('folio-web', port_forwards=['5173:8080'], resource_deps=['folio-api'], labels=['frontend'],
             links=[link('http://localhost:5173', 'Folio Web')])

# ---------------------------------------------------------------- Tests (manual)
local_resource('test-go', cmd='make test-api test-ocr', auto_init=False,
               trigger_mode=TRIGGER_MODE_MANUAL, labels=['tests'])
local_resource('test-ts', cmd='make test-shared', auto_init=False,
               trigger_mode=TRIGGER_MODE_MANUAL, labels=['tests'])
