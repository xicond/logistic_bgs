#!/bin/bash

nohup docker compose -f docker-compose.yml -f docker-compose.sync.yml up --watch api > watch.log 2>&1 &