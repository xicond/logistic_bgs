<template>
  <div class="ping-page">
    <div class="ping-card glass-panel">
      <div class="header">
        <div class="icon-wrap">
          <el-icon :size="28">
            <Connection />
          </el-icon>
        </div>
        <h2>API Gateway Health Check</h2>
        <p>Public probe testing the Gin Gonic <code>GET /api/probe</code> endpoint</p>
      </div>

      <div class="status-display" :class="{ success: isSuccess }">
        <div class="status-indicator">
          <span class="dot"></span>
          <span class="status-title">{{ isSuccess ? 'Gateway Operational' : (loading ? 'Testing...' : 'Offline')
          }}</span>
        </div>
        <div class="ping-val font-mono">{{ isSuccess ? responseText : 'Not tested yet' }}</div>
        <div v-if="latency !== null" class="latency-tag">
          Round-trip: {{ latency }}ms
        </div>
      </div>

      <div class="actions">
        <el-button type="primary" size="large" :loading="loading" @click="testPing">
          <el-icon>
            <Refresh />
          </el-icon>
          Re-test Gateway
        </el-button>

        <router-link to="/login" class="back-link">
          <el-button plain size="large">
            Close
          </el-button>
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { systemService } from '@/services'
import axios from 'axios'
import { Connection, Refresh } from '@element-plus/icons-vue'

const loading = ref(false)
const isSuccess = ref(false)
const latency = ref<number | null>(null)
const responseText = ref<string>('// Initiating check...')

let currentAbortController: AbortController | null = null

async function testPing() {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController

  loading.value = true
  // const start = performance.now()
  try {
    isSuccess.value = false
    latency.value = 0
    const data = await systemService.pingRest(controller.signal)
    // latency.value = Math.round(performance.now() - start)
    // isSuccess.value = data.message === 'pong'
    // responseText.value = JSON.stringify(data, null, 2)

    if (data.ok) {
      isSuccess.value = true
      latency.value = data.totalMs
      responseText.value = 'PONG'
    } else {
      isSuccess.value = false
      latency.value = data.totalMs
      responseText.value = data.error || 'Error'
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    isSuccess.value = false
    latency.value = 0
    if (axios.isAxiosError(err)) {
      responseText.value = JSON.stringify(err.response?.data || { error: err.message }, null, 2)
    } else if (err instanceof Error) {
      responseText.value = JSON.stringify({ error: err.message }, null, 2)
    } else {
      responseText.value = JSON.stringify({ error: 'Unknown ping error' }, null, 2)
    }
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

onMounted(() => {
  testPing()
})

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
})
</script>

<style scoped>
.ping-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}

.ping-card {
  width: 100%;
  max-width: 500px;
  padding: 36px;
  text-align: center;
}

.icon-wrap {
  width: 52px;
  height: 52px;
  border-radius: 12px;
  background: rgba(6, 182, 212, 0.15);
  color: #22d3ee;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto 16px;
}

.header h2 {
  font-size: 22px;
  font-weight: 700;
  margin-bottom: 6px;
}

.header p {
  color: var(--text-secondary);
  font-size: 13px;
  margin-bottom: 24px;
}

.status-display {
  background: rgba(0, 0, 0, 0.3);
  border: 1px solid var(--border-color);
  border-radius: 12px;
  padding: 20px;
  margin-bottom: 24px;
  text-align: left;
}

.status-display.success {
  border-color: rgba(16, 185, 129, 0.4);
}

.status-indicator {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--danger);
}

.status-display.success .dot {
  background: var(--success);
  box-shadow: 0 0 8px var(--success);
}

.status-title {
  font-size: 14px;
  font-weight: 600;
}

.response-payload pre {
  background: rgba(0, 0, 0, 0.4);
  padding: 12px;
  border-radius: 6px;
  font-size: 12px;
  color: #a5f3fc;
  overflow-x: auto;
}

.latency-tag {
  margin-top: 10px;
  font-size: 12px;
  color: var(--text-secondary);
  text-align: right;
}

.actions {
  display: flex;
  gap: 12px;
  justify-content: center;
}

.back-link {
  text-decoration: none;
}
</style>
