# The image is the no-Node-24 install path for the CLI; npm is the default one — see
# CLAUDE.md's "The CLI and its OpenAPI contract". Multi-stage so the published image carries
# only the compiled dist/ and production dependencies (just `commander`), not
# TypeScript/openapi-typescript or the generated OpenAPI contract's build tooling.

FROM node:24-alpine AS build
WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY tsconfig.json ./
COPY src ./src
RUN npm run build
RUN npm prune --omit=dev

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production

RUN apk upgrade --no-cache \
    && rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
        /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack \
        /opt/yarn* /usr/local/bin/yarn /usr/local/bin/yarnpkg
RUN ! command -v npm && ! command -v npx && ! command -v corepack && ! command -v yarn
COPY package.json ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
RUN chown -R node:node /app

USER node
ENTRYPOINT ["node", "dist/index.js"]
