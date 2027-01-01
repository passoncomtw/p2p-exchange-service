# ── Stage 1: Build ────────────────────────────────────────────────────────────
FROM node:22-alpine AS builder

# build context 為 frontend/，容器內維持與 repo 相同的相對位置
WORKDIR /app/service-console

COPY service-console/package.json service-console/yarn.lock ./
RUN yarn install --ignore-scripts

COPY pkg/console-web /app/pkg/console-web
COPY service-console .
# 有帶入時覆寫 .env.production 的後端網址（本地啟動用）
ARG VITE_API_URL
RUN yarn build

# ── Stage 2: Runtime ──────────────────────────────────────────────────────────
FROM nginx:1.27-alpine

COPY --from=builder /app/service-console/dist /usr/share/nginx/html

# SPA fallback: 所有路由都回傳 index.html
RUN printf 'server {\n\
    listen 3000;\n\
    root /usr/share/nginx/html;\n\
    index index.html;\n\
    location / {\n\
        try_files $uri $uri/ /index.html;\n\
    }\n\
    gzip on;\n\
    gzip_types text/css application/javascript application/json image/svg+xml;\n\
}\n' > /etc/nginx/conf.d/default.conf

EXPOSE 3000

CMD ["nginx", "-g", "daemon off;"]
