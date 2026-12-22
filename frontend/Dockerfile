# Режим разработки: Vite dev server с HMR. Исходники монтируются через docker compose.
FROM node:22-alpine AS development
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
EXPOSE 5173
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0", "--port", "5173"]

FROM node:22-alpine AS build
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
COPY docs/ /docs/
COPY README.md /README.md
COPY backend/internal/mocks/README.md /backend/internal/mocks/README.md
RUN npm run build

FROM nginx:stable-alpine AS production
COPY frontend/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
