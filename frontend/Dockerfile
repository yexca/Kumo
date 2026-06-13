FROM node:24-alpine AS build

WORKDIR /src
COPY package.json package-lock.json* ./
RUN npm install
COPY . .
RUN npm run build

FROM node:24-alpine

WORKDIR /app
ENV FRONTEND_PORT=7651
ENV BACKEND_URL=http://backend:8080
COPY --from=build /src/dist /app/dist
COPY server.mjs /app/server.mjs
EXPOSE 7651
CMD ["node", "server.mjs"]
