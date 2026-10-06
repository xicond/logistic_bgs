# Stage 1: Dependencies installation
FROM node:22-alpine AS deps

WORKDIR /app

COPY package*.json ./
RUN npm ci

# Stage 2: Development environment (live reload with Vite dev server)
FROM deps AS development

WORKDIR /app

EXPOSE 5173

CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]

# Stage 3: Production Builder
FROM deps AS builder

WORKDIR /app

ARG APP_VERSION=1.0.0
ENV VITE_APP_VERSION=$APP_VERSION

COPY . .
RUN npm run build

# Stage 4: Production Nginx Server
FROM nginx:alpine AS runtime

COPY --from=builder /app/dist /usr/share/nginx/html
COPY nginx.prod.conf /etc/nginx/conf.d/default.conf

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
