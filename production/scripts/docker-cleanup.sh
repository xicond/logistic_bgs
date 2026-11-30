#!/usr/bin/env bash
set -euo pipefail

echo "=========================================="
echo " Docker Cleanup: Exited & Zombie Containers"
echo " Date: $(date)"
echo "=========================================="

# 1. Hapus container berstatus 'exited' atau 'dead'
echo "[1/3] Membersihkan container Exited / Dead..."
EXITED_CONTAINERS=$(docker ps -a --filter "status=exited" --filter "status=dead" -q)
if [ -n "$EXITED_CONTAINERS" ]; then
    echo "$EXITED_CONTAINERS" | xargs -r docker rm -v
    echo "Container exited/dead berhasil dihapus."
else
    echo "Tidak ada container exited/dead."
fi

# 2. Hapus Zombie Container (container running di Docker engine tapi tugas Swarm-nya sudah shutdown/complete)
echo "[2/3] Memeriksa zombie containers dari Docker Swarm..."
ACTIVE_SWARM_TASKS=$(docker service ls -q 2>/dev/null | xargs -r docker service ps --filter "desired-state=running" -q 2>/dev/null || true)

ZOMBIE_COUNT=0
# Loop semua running container yang merupakan bagian dari swarm
for cid in $(docker ps -q --filter "label=com.docker.swarm.task.id"); do
    task_id=$(docker inspect --format '{{ index .Config.Labels "com.docker.swarm.task.id" }}' "$cid" 2>/dev/null || true)
    if [ -n "$task_id" ]; then
        # Cek apakah task_id ini masih ada di active swarm tasks
        if ! echo "$ACTIVE_SWARM_TASKS" | grep -qw "$task_id"; then
            cname=$(docker inspect --format '{{.Name}}' "$cid" 2>/dev/null || true)
            echo "Menghapus Zombie container: $cname ($cid, Task: $task_id)"
            docker rm -f "$cid" 2>/dev/null || true
            ZOMBIE_COUNT=$((ZOMBIE_COUNT + 1))
        fi
    fi
done

if [ "$ZOMBIE_COUNT" -eq 0 ]; then
    echo "Tidak ditemukan zombie container."
fi

# 3. Bersihkan dangling images dan unused networks
echo "[3/3] Membersihkan dangling images & unused networks..."
docker image prune -f --filter "dangling=true" 2>/dev/null || true
docker network prune -f 2>/dev/null || true

echo "=========================================="
echo " Cleanup Selesai! Kondisi Memory Sekarang:"
free -h
echo "=========================================="
