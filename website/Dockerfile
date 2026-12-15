FROM golang:1.25-alpine AS wasm-builder
WORKDIR /src
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal
RUN sh cmd/squix-wasm/build.sh website/public/learn

FROM node:24-alpine AS build
WORKDIR /app/website
COPY website/package.json ./
COPY website/package-lock.json ./
RUN npm ci
COPY website/ ./
COPY docs/ ../docs/
COPY --from=wasm-builder /src/website/public/learn ./public/learn
RUN npm run build

FROM nginx:alpine AS serve
COPY website/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/website/dist /usr/share/nginx/html
EXPOSE 80
