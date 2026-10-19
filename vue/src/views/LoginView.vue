<template>
  <div class="login-container">
    <div class="top-theme-bar">
      <el-dropdown trigger="click" @command="handleThemeCommand">
        <el-button plain size="small" class="theme-btn">
          <el-icon v-if="themeStore.mode === 'light'">
            <Sunny />
          </el-icon>
          <el-icon v-else-if="themeStore.mode === 'dark'">
            <Moon />
          </el-icon>
          <el-icon v-else>
            <Monitor />
          </el-icon>
          <span>{{ themeLabel }}</span>
        </el-button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="light">
              <el-icon>
                <Sunny />
              </el-icon> Light Theme
            </el-dropdown-item>
            <el-dropdown-item command="dark">
              <el-icon>
                <Moon />
              </el-icon> Dark Theme
            </el-dropdown-item>
            <el-dropdown-item command="auto">
              <el-icon>
                <Monitor />
              </el-icon> System Default
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>

    <div class="background-decorations">
      <div class="blur-circle circle-1"></div>
      <div class="blur-circle circle-2"></div>
    </div>

    <div class="login-card glass-panel">
      <div class="brand-header">
        <div class="logo-badge">
          <el-icon :size="28">
            <Van />
          </el-icon>
        </div>
        <h1 class="brand-title">Logistic <span class="gradient-text">BGS</span></h1>
        <p class="brand-subtitle">Enterprise Logistic Management</p>
      </div>

      <el-alert v-if="authStore.error" :title="authStore.error" type="error" show-icon :closable="true"
        class="login-alert" />

      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" class="login-form"
        @keyup.enter="handleLogin">
        <el-form-item label="Username" prop="username">
          <el-input v-model="form.username" placeholder="Enter username" size="large" clearable :prefix-icon="UserIcon"
            autocomplete="webauthn username" />
        </el-form-item>

        <el-form-item label="Password" prop="password">
          <el-input v-model="form.password" type="password" placeholder="Enter your password" size="large" clearable
            show-password :prefix-icon="LockIcon" autocomplete="webauthn current-password" />
        </el-form-item>

        <!-- <div class="quick-credentials">
          <el-button link type="info" size="small" @click="fillDemoCredentials">
            <el-icon>
              <Key />
            </el-icon>
            Fill Demo Credentials (admin / password)
          </el-button>
        </div> -->

        <el-button type="primary" size="large" class="submit-button" :loading="authStore.loading" @click="handleLogin">
          Sign In
        </el-button>
      </el-form>

      <div class="login-footer">
        <router-link to="/ping" class="ping-link">
          <el-icon>
            <Connection />
          </el-icon>
          Check API Gateway Ping
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useThemeStore, type ThemeMode } from '@/stores/theme'
import { User as UserIcon, Lock as LockIcon, Van, Connection, Sunny, Moon, Monitor } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const themeStore = useThemeStore()

const themeLabel = computed(() => {
  switch (themeStore.mode) {
    case 'light':
      return 'Light'
    case 'dark':
      return 'Dark'
    default:
      return 'Auto'
  }
})

function handleThemeCommand(command: string) {
  themeStore.setMode(command as ThemeMode)
}

const formRef = ref<FormInstance>()
const form = reactive({
  username: '',
  password: '',
})

const rules: FormRules = {
  username: [
    { required: true, message: 'Username is required', trigger: 'blur' },
    { min: 3, message: 'Minimum 3 characters', trigger: 'blur' },
  ],
  password: [
    { required: true, message: 'Password is required', trigger: 'blur' },
    { min: 6, message: 'Minimum 6 characters', trigger: 'blur' },
  ],
}

// function fillDemoCredentials() {
//   form.username = 'admin'
//   form.password = 'password'
// }

async function handleLogin() {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (!valid) return

    const success = await authStore.login(form.username, form.password)
    if (success) {
      const redirectQuery = route.query.redirect as string | undefined
      const isSafeRedirect =
        redirectQuery &&
        redirectQuery.startsWith('/') &&
        !redirectQuery.startsWith('//') &&
        !redirectQuery.includes('://')
      const redirectPath = isSafeRedirect ? redirectQuery : '/dashboard'
      router.push(redirectPath)
    }
  })
}
</script>

<style scoped>
.login-container {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
  overflow: hidden;
  padding: 24px;
}

.top-theme-bar {
  position: absolute;
  top: 24px;
  right: 24px;
  z-index: 20;
}

.theme-btn {
  display: flex;
  align-items: center;
  gap: 6px;
  border-radius: 20px;
  padding: 6px 12px;
}

.background-decorations {
  position: absolute;
  inset: 0;
  pointer-events: none;
  overflow: hidden;
}

.blur-circle {
  position: absolute;
  border-radius: 50%;
  filter: blur(120px);
  opacity: 0.35;
}

.circle-1 {
  width: 500px;
  height: 500px;
  background: #6366f1;
  top: -150px;
  right: -100px;
}

.circle-2 {
  width: 450px;
  height: 450px;
  background: #06b6d4;
  bottom: -150px;
  left: -100px;
}

.login-card {
  width: 100%;
  max-width: 460px;
  padding: 40px;
  position: relative;
  z-index: 10;
  animation: fadeIn 0.4s ease-out;
}

@keyframes fadeIn {
  from {
    opacity: 0;
    transform: translateY(12px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.brand-header {
  text-align: center;
  margin-bottom: 28px;
}

.logo-badge {
  width: 56px;
  height: 56px;
  margin: 0 auto 16px;
  border-radius: 14px;
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.2), rgba(6, 182, 212, 0.2));
  border: 1px solid rgba(99, 102, 241, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  color: #818cf8;
}

.brand-title {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.5px;
  margin-bottom: 6px;
}

.brand-subtitle {
  font-size: 14px;
  color: var(--text-secondary);
}

.login-alert {
  margin-bottom: 20px;
}

.login-form {
  margin-top: 10px;
}

.quick-credentials {
  margin-bottom: 20px;
  text-align: right;
}

.submit-button {
  width: 100%;
  height: 48px;
  font-size: 15px;
  margin-top: 8px;
}

.login-footer {
  margin-top: 24px;
  text-align: center;
  border-top: 1px solid var(--border-color);
  padding-top: 20px;
}

.ping-link {
  color: var(--text-secondary);
  font-size: 13px;
  text-decoration: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  transition: var(--transition);
}

.ping-link:hover {
  color: var(--accent-secondary);
}

/* Responsive media queries utilizing Tailwind breakpoints */
@media (max-width: 639px) {
  .login-card {
    padding: 28px 20px;
    margin: 16px;
    border-radius: 16px;
  }

  .brand-title {
    font-size: 22px;
  }

  .brand-subtitle {
    font-size: 13px;
  }

  .top-theme-bar {
    top: 14px;
    right: 14px;
  }
}
</style>
