# Troubleshooting

## Quick checks

```bash
curl http://localhost:8091/api/health   # the API process answers
curl http://localhost:8091/api/ready    # and can reach its storage
```

Run the server with `LOG_LEVEL=DEBUG` for more detail, and `LOG_ALL_REQUESTS=true` to log successful requests too. All settings are in [CONFIGURATION.md](CONFIGURATION.md).

## The server does not start

- **Port in use:** find the process with `lsof -i :8091`, or set `PORT`. The debug server uses `DEBUG_PORT` (8092).
- **`malformed GOMEMLIMIT`:** give the value in bytes. The Go runtime rejects `1GB`.
- **`Environment validation failed`:** `S3_ENDPOINT` and `OTEL_EXPORTER_OTLP_ENDPOINT` need a port, such as `localhost:9000`.

## Uploads

- **"Max file size" or HTTP 413:** raise `MAX_UPLOAD_SIZE`, a number of MB such as `100`. Behind nginx, raise `client_max_body_size` as well.
- **The file is rejected:** export it again as described on the Docs page. This checks a file without importing it:

  ```bash
  curl -F "playerFile=@export.html" http://localhost:8091/api/upload/preflight
  ```

- **"This save could not be stored on the server":** storage failed three times after the upload. The dataset is only in the server's memory and is lost when it restarts. Check `/api/ready`, then import the save again. `/api/dataset-status/{datasetId}` reports `pending`, `saved` or `failed`.

## Storage

- **HTTP 503, `storage_unavailable`:** the server cannot reach storage. Datasets are not lost. Check `/api/ready`, the `S3_*` settings and the storage service itself.
- **HTTP 404, `dataset_not_found`:** the dataset does not exist. It may have passed `DATASET_RETENTION_DAYS`.

To run MinIO locally:

```bash
docker run -p 9000:9000 -p 9001:9001 minio/minio server /data --console-address ":9001"
```

## AI features

- **HTTP 429:** the client sent more than `LLM_RATE_LIMIT_PER_MINUTE` requests in a minute.
- **"no API key provided":** add a key in Settings.
- **A custom endpoint fails:** it must use `https://` and a public address.

## Browser errors

- **CORS errors:** add the frontend's origin to `CORS_ALLOWED_ORIGINS`. In development, use port 3000, which passes `/api` on to the server.
- **The frontend calls the wrong server:** check `/config.js`, which the container writes from `API_ENDPOINT` when it starts.

## Kubernetes

```bash
kubectl get pods -l app=v2fmdash
kubectl logs deploy/v2fmdash --tail=100
kubectl describe pod -l app=v2fmdash   # events, probe failures, OOM kills
```

- **The pod is not ready:** `/api/ready` cannot reach storage.
- **The pod is killed for using too much memory:** see [PERFORMANCE.md](PERFORMANCE.md#memory).

## High memory or CPU use

See [profiling](PERFORMANCE.md#profiling).
