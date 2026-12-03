# Build stage — always runs on the native host platform so Metro bundling
# doesn't run under QEMU emulation (which hangs on arm64 cross-builds).
# The expo export output is pure HTML/JS/CSS and is platform-independent.
FROM --platform=$BUILDPLATFORM node:24-alpine AS build
WORKDIR /app

# Accept build arguments
ARG EXPO_PUBLIC_API_URL
ENV EXPO_PUBLIC_API_URL=$EXPO_PUBLIC_API_URL

# Copy package files and install dependencies. The cache mount keeps downloaded
# tarballs between builds, so a lockfile bump only fetches what changed.
COPY package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --legacy-peer-deps

# Copy source and build the web export
COPY . .
RUN npx expo export --platform web

# Production stage — serve static files
FROM node:24-alpine
# Install the reviewed server version; package managers are build-time tools only.
RUN apk upgrade --no-cache && apk add --no-cache curl \
    && npm install -g --ignore-scripts --no-audit --no-fund serve@14.2.8 \
    && rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
        /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack \
        /opt/yarn* /usr/local/bin/yarn /usr/local/bin/yarnpkg /root/.npm
RUN ! command -v npm && ! command -v npx && ! command -v corepack \
    && ! command -v yarn \
    && node /usr/local/bin/serve --version
WORKDIR /app
COPY --from=build /app/dist ./dist
RUN chown -R node:node /app

USER node
CMD ["sh", "-c", "serve -s dist -l tcp://0.0.0.0:${PORT:-8081}"]
