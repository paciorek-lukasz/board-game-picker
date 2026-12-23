# Build from this directory:  docker build -t game-night/web:dev web
# VITE_DEMO_PASSWORD (build argument) turns on the buttons of the demo accounts; leave it empty
# anywhere that is not a public demo.

FROM node:26-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG VITE_DEMO_PASSWORD=""
ENV VITE_DEMO_PASSWORD=$VITE_DEMO_PASSWORD
RUN npm run build


FROM nginxinc/nginx-unprivileged:alpine
COPY nginx/security-headers.conf /etc/nginx/security-headers.conf
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
ENV GATEWAY_UPSTREAM=gateway:8080
# the network of the proxy in front of nginx (see nginx/default.conf.template); loopback = trust nobody
ENV TRUSTED_PROXY_CIDR=127.0.0.1/32
EXPOSE 8080
