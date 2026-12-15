# Build stage
FROM node:20-alpine AS build

WORKDIR /app

# Copy package files
COPY package*.json ./

# Install dependencies
RUN npm ci

# Copy source code
COPY . .

# Build the application with API URL for Docker
ARG VITE_API_URL=/api
# Environnement et version injectés par la pipeline CI/CD (dev ou production)
ARG APP_ENV=development
ARG APP_VERSION=local
ENV VITE_API_URL=$VITE_API_URL
ENV VITE_APP_ENV=$APP_ENV
ENV VITE_APP_VERSION=$APP_VERSION
RUN npm run build

# Production stage
FROM nginx:alpine

# Copy built assets from build stage
COPY --from=build /app/dist /usr/share/nginx/html

# Copy nginx configuration
COPY nginx.conf /etc/nginx/conf.d/default.conf

# Expose port 80
EXPOSE 80

# Start nginx
CMD ["nginx", "-g", "daemon off;"]
