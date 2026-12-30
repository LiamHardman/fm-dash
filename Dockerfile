# The built site is the same for every platform, so build it once, without emulation
FROM --platform=$BUILDPLATFORM node:26-alpine AS vue-builder
LABEL stage=vue-builder
WORKDIR /app-vue

# Copy package files for better caching and consistent dependency versions
COPY package.json package-lock.json ./

# Use npm ci with BuildKit cache mount for faster, reproducible builds
RUN --mount=type=cache,target=/root/.npm \
    npm ci --legacy-peer-deps

# Copy only necessary source files (dockerignore filters out the rest)
COPY src ./src
COPY public ./public
COPY assets ./assets
COPY index.html vite.config.js ./

# Build the Vue application
RUN npm run build

# Go cross-compiles, so the compiler always runs natively, without emulation
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS go-builder
LABEL stage=go-builder
WORKDIR /app-go
RUN apk add --no-cache ca-certificates git

COPY src/api/go.mod src/api/go.sum ./

# Use BuildKit cache mount for Go modules
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && \
    go mod verify

COPY src/api/ ./

# Build for the image's platform, with cache mounts for faster compilation
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH GOEXPERIMENT=jsonv2 go build -ldflags="-w -s" -o /app-go/v2fmdash-server .

# Use Alpine for the final image instead of Debian
FROM alpine:3.23
LABEL stage=final-image
WORKDIR /app

# Install only essential packages, use nginx from Alpine repos
RUN apk add --no-cache \
    nginx \
    nginx-mod-http-brotli \
    ca-certificates \
    && rm -rf /var/cache/apk/*

COPY nginx.conf /etc/nginx/nginx.conf

# Create application user with Alpine-compatible commands. nginx logs to the container's output.
RUN addgroup -S appgroup && adduser -S appuser -G appgroup -h /app -s /sbin/nologin \
    && chown -R nginx:nginx /var/log/nginx /var/lib/nginx \
    && touch /run/nginx.pid && chown nginx:nginx /run/nginx.pid \
    && ln -sf /dev/stdout /var/log/nginx/access.log \
    && ln -sf /dev/stderr /var/log/nginx/error.log

# Set owners while copying: a later chown would store every file a second time.
COPY --chmod=755 entrypoint.sh /usr/local/bin/entrypoint.sh
COPY --from=go-builder --chown=appuser:appgroup /app-go/public ./public/

# Copy the utils directory containing teams_data.json
COPY --from=go-builder /app-go/utils ./utils/

COPY --from=vue-builder --chown=nginx:nginx /app-vue/dist /var/www/html/
COPY --from=go-builder --chown=appuser:appgroup /app-go/v2fmdash-server .

EXPOSE 8080

ENV PORT_GO_API=8091
ENV PORT_NGINX=8080

CMD ["/usr/local/bin/entrypoint.sh"]
