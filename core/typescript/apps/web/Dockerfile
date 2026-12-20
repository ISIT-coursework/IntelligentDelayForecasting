FROM node:26-alpine AS build
WORKDIR /workspace
COPY .yarn/ .yarn/
COPY package.json yarn.lock .yarnrc.yml ./
COPY apps/web/package.json apps/web/
COPY libs/api/package.json libs/api/
RUN node .yarn/releases/yarn-*.cjs workspaces focus @idf/web
COPY . .
ARG VERSION=dev
ARG COMMIT=dev
RUN VITE_BUILD_VERSION=$VERSION VITE_BUILD_COMMIT=$COMMIT node .yarn/releases/yarn-*.cjs workspace @idf/web build
FROM nginxinc/nginx-unprivileged:alpine
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /workspace/apps/web/dist /usr/share/nginx/html
EXPOSE 8080
