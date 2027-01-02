# Configuration

FM-Dash is configured with environment variables. There is no configuration file.

A Go test (`src/api/docs_config_test.go`) checks that the tables below list exactly the variables that the server reads.

## Server

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | `8091` | Port of the API |
| `DEBUG_PORT` | `8092` | Port of the debug server: pprof, `/api/debug/*` and `/api/memory-optimization`. Keep it off the internet |
| `CORS_ALLOWED_ORIGINS` | local development origins | Comma-separated origins that may call the API from a browser. Not needed when nginx serves the frontend and API together |
| `SHUTDOWN_TIMEOUT_SECONDS` | `25` | Time to finish requests and save uploads after SIGTERM. Keep it below the container's grace period |
| `ENVIRONMENT` | `development` | `production` turns off the `LOCAL_LLM_*` settings. Also reported in telemetry |
| `USE_PROTOBUF` | `false` | Store datasets as protobuf rather than JSON |

## Uploads and datasets

| Variable | Default | Meaning |
|---|---|---|
| `MAX_UPLOAD_SIZE` | `20` | Largest upload in MB, as a plain number (`100`, not `100MB`). nginx has its own limit, `client_max_body_size` |
| `DATASET_RETENTION_DAYS` | `30` | Days before an unused dataset is deleted. The demo is never deleted |
| `DATASET_CACHE_MAX_BYTES` | `671088640` (640 MiB) | Decoded datasets kept in memory, in bytes. `0` turns the cache off |
| `DISABLE_IN_MEMORY_DATASET_CACHE` | | Retired: only logs a warning. Use `DATASET_CACHE_MAX_BYTES` |

## Storage

With `S3_ENDPOINT`, `S3_ACCESS_KEY` and `S3_SECRET_KEY` set, datasets go to S3-compatible storage. Otherwise they go to local files.

| Variable | Default | Meaning |
|---|---|---|
| `S3_ENDPOINT` | | Host and port, such as `localhost:9000` |
| `S3_ACCESS_KEY` | | Access key |
| `S3_SECRET_KEY` | | Secret key |
| `S3_USE_SSL` | `false` | Use HTTPS |
| `S3_BUCKET_NAME` | `v2fmdash` | Bucket for datasets |
| `S3_FACES_BUCKET` | the dataset bucket | Bucket for player faces |
| `S3_LOGOS_BUCKET` | the dataset bucket | Bucket for club logos |
| `DATASETS_DIR` | `./datasets` | Directory for datasets without S3 |
| `IMAGE_API_URL` | | External image service for faces and logos (see below) |
| `FACES_DIR` | `./faces` | Local player faces |
| `LOGOS_DIR` | `./logos` | Local club logos |
| `REGEN_DIR` | `./regen` | Local faces for newgens |

## AI features

Users normally enter their own API key in Settings, which the browser sends with each request.

| Variable | Default | Meaning |
|---|---|---|
| `OPENAI_API_KEY` | | Key to use when a request has none. Everyone who can reach the app can then spend its credit |
| `LLM_RATE_LIMIT_PER_MINUTE` | `20` | AI requests allowed per client per minute. `0` turns the limit off |
| `LOCAL_LLM_BASE_URL` | | OpenAI-compatible server for development, such as `http://localhost:11434/v1` |
| `LOCAL_LLM_MODEL` | `ornith` | Model to request from that server |
| `LOCAL_LLM_TIMEOUT_SECONDS` | `45` | Timeout for that server. Keep it below 120 |

## Logging and telemetry

See [logging.md](logging.md) for log levels.

| Variable | Default | Meaning |
|---|---|---|
| `LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN` or `CRITICAL` |
| `LOG_ALL_REQUESTS` | `false` | Log successful requests too |
| `OTEL_ENABLED` | `false` | Send traces, metrics and logs with OpenTelemetry |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `signoz-otel-collector.signoz-helm:4317` | Collector host and port |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Connect to the collector without TLS |
| `OTEL_TRACES_ENABLED`, `OTEL_METRICS_ENABLED`, `OTEL_LOGS_ENABLED`, `OTEL_RUNTIME_METRICS_ENABLED` | `true` | Turn one signal off |
| `OTEL_TRACE_SAMPLE_RATE` | chosen from `ENVIRONMENT` | Share of traces to keep, from `0` to `1` |
| `OTEL_METRIC_EXPORT_INTERVAL` | chosen from `ENVIRONMENT` | Time between metric exports, such as `30s` |
| `OTEL_RESOURCE_DETECTION_TIMEOUT` | `5s` | Time allowed to detect the host and container |
| `OTEL_BSP_SCHEDULE_DELAY` | `5s` | Longest wait before a batch of spans is sent |
| `OTEL_BSP_MAX_EXPORT_BATCH_SIZE` | `512` | Spans per batch |
| `OTEL_BSP_MAX_QUEUE_SIZE` | `2048` | Spans waiting to be sent before more are dropped |
| `OTEL_BSP_EXPORT_TIMEOUT` | `30s` | Timeout of one export |
| `ENABLE_METRICS` | `true` | `false` stops the server recording its own metrics |

These only label telemetry:

| Variable | Default |
|---|---|
| `SERVICE_NAME` | `v2fmdash-api` |
| `SERVICE_VERSION` | `v1.0.0` |
| `SERVICE_NAMESPACE` | `fmdash` |
| `HOSTNAME` | `unknown` |
| `DEPLOYMENT_REGION`, `DEPLOYMENT_ZONE`, `DEPLOYMENT_CLUSTER` | |
| `GIT_REPOSITORY_URL`, `GIT_COMMIT_SHA`, `GIT_BRANCH`, `GIT_TAG` | |
| `BUILD_ID`, `BUILD_TIMESTAMP`, `BUILD_PIPELINE` | |

## Go runtime

| Variable | Default | Meaning |
|---|---|---|
| `GOMEMLIMIT` | none | Soft memory limit. Use bytes: the Go runtime refuses to start on values such as `1GB` |

`GOGC` has no effect: the server sets it to 150.

## Frontend

| Setting | Where | Meaning |
|---|---|---|
| `API_ENDPOINT` | container environment | API origin, written to `/config.js` when the unified container starts. Leave it empty when nginx serves both |
| `VITE_API_ENDPOINT` | build time | API origin when `/config.js` sets none |
| `VITE_GA_TRACKING_ID` | build time | Google Analytics ID |

In development, `npm run dev` serves the frontend on port 3000 and passes `/api` to `http://localhost:8091` (see `vite.config.js`).

## Kubernetes

The manifests are in `kube/`. Two values must agree: the `preStop` sleep plus `SHUTDOWN_TIMEOUT_SECONDS` must be less than `terminationGracePeriodSeconds`, or uploads that are still being saved are lost.

`/api/ready` is the readiness probe: it checks storage. `/api/health` is the liveness probe: it does not, because restarting the server cannot repair storage and would lose unsaved uploads.

## Image Storage Configuration

The application supports multiple methods for serving player faces and team logos, with automatic fallback mechanisms for maximum reliability.

### Image Loading Priority

When requesting player faces or team logos, the system follows this priority order:

1. **External Image API** (if `IMAGE_API_URL` is configured)
2. **S3/MinIO Storage** (if S3 is configured and enabled)
3. **Local File Storage** (fallback to local directories)

### External Image API Configuration

To use an external CDN or image API service (recommended for production):

```bash
# Set the base URL for your external image service
IMAGE_API_URL=https://sortitoutsi.b-cdn.net/uploads
```

When configured, the system will redirect image requests to:
- **Player Faces**: `{IMAGE_API_URL}/face/{playerUID}.png?width=256`
- **Team Logos**: `{IMAGE_API_URL}/team/{teamId}.png?width=256`

#### Example External URLs

For the CDN URL `https://sortitoutsi.b-cdn.net/uploads`:
- Player face: `https://sortitoutsi.b-cdn.net/uploads/face/123456.png?width=256`
- Team logo: `https://sortitoutsi.b-cdn.net/uploads/team/5000.png?width=256`

### Local Storage Configuration

For local development or when external APIs are unavailable:

```bash
# Local directory paths (relative to application root)
FACES_DIR=./faces                   # Directory containing player face images
LOGOS_DIR=./logos                   # Directory containing team logo images
```

Expected directory structure:
```
faces/
├── 123456.png                     # Player UID as filename
├── 789012.png
└── ...

logos/
└── Clubs/
    └── Normal/
        └── Normal/
            ├── 5000.png            # Team ID as filename
            ├── 5001.png
            └── ...
```

### S3/MinIO Storage Configuration

For cloud storage with S3-compatible services:

```bash
# S3 bucket configuration (uses same bucket as datasets by default)
S3_FACES_BUCKET=fm-dash-faces       # Optional: separate bucket for faces
S3_LOGOS_BUCKET=fm-dash-logos       # Optional: separate bucket for logos
```

Expected S3 object structure:
```
faces/
├── 123456.png
├── 789012.png
└── ...

logos/Clubs/Normal/Normal/
├── 5000.png
├── 5001.png
└── ...
```

### Using or Updating a Facepack

1. Take the pack's `.png` files that are named by player UID, such as `28049320.png`. Its `config.xml` is not needed.
2. Put them directly in `FACES_DIR`, or under `faces/` in the S3 bucket (at the root of `S3_FACES_BUCKET` if you set one), replacing the ones with the same name. With the AWS CLI:

   ```bash
   aws s3 sync ./my-facepack s3://v2fmdash/faces/ --endpoint-url http://your-s3-host:9000 --exclude "*" --include "*.png"
   ```

Add `--delete` to also remove faces that the new pack does not have. There is no need to restart FM-Dash, but browsers keep a face for up to 24 hours. Leave `IMAGE_API_URL` unset: it takes priority over both.

The player cards fit DF11 pictures (220x276, head and shoulders) and square pictures of the head alone without any editing.

### Generated Faces for Newgens

A player without a picture of their own gets one from a pack of generated faces. Copy the pack with its folders as they are into `REGEN_DIR`, or under `regen/` in the S3 bucket of the faces, and restart FM-Dash:

```
regen/
├── Anglosphere/
│   ├── PP11Anglosphere0001.png
│   └── ...
├── WestAfrica/
├── ...
└── WF/                            # women
    ├── England/
    └── ...
```

File names do not matter. A `Staff` folder is not used. The folder is chosen by the player's gender, ethnicity, nationality and second nationalities, which save imports have; HTML and CSV exports usually give the nationality alone. The rules, with the names of all folders, are in `src/api/regen_groups.go`. A folder that is missing leaves its players without a generated face.

A player keeps the same face as long as the files in their folder stay the same.

### Configuration Examples

#### Production with External CDN

```bash
# Recommended for production - fastest performance
IMAGE_API_URL=https://your-cdn.com/fm24-images

# Fallback configuration (optional)
S3_FACES_BUCKET=fm-dash-faces
S3_LOGOS_BUCKET=fm-dash-logos
FACES_DIR=./faces
LOGOS_DIR=./logos
```

#### Development with Local Images

```bash
# For local development
FACES_DIR=./assets/faces
LOGOS_DIR=./assets/logos
```

#### Hybrid Configuration

```bash
# Use CDN for most images, S3 for fallback
IMAGE_API_URL=https://your-cdn.com/fm24-images
S3_ENDPOINT=s3.amazonaws.com
S3_BUCKET_NAME=fm-dash-data
S3_FACES_BUCKET=fm-dash-faces
S3_LOGOS_BUCKET=fm-dash-logos
```

### Image Format Requirements

- **Format**: PNG (recommended) or JPG
- **Naming**: 
  - Player faces: `{playerUID}.png`
  - Team logos: `{teamId}.png`
- **Size**: Any size (application will add `?width=256` parameter for optimization)

### Troubleshooting Image Issues

1. **Images not loading**: Check the browser developer console for 404 errors
2. **Slow image loading**: Consider using a CDN with the `IMAGE_API_URL` option
3. **CORS issues with external images**: Ensure your CDN supports CORS headers
