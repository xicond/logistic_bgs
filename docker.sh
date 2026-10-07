#!/bin/bash

# Kill any existing watch processes first
pkill -f "docker compose.*up --watch api" || true
sleep 1

# Start fresh docker compose watch in the background
nohup docker compose -f docker-compose.yml -f docker-compose.sync.yml up --watch api > watch.log 2>&1 &
sleep 1

# Verify PID of running watch process
pgrep -f "docker compose.*up --watch api"