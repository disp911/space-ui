import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api'
import { config } from '../config'

/** Whether the browser holds a panel session. */
export const useSession = defineStore('session', () => {
  const loggedIn = ref(config.loggedIn)

  /** Throws ApiError when the server refuses the credentials. */
  async function login(username: string, password: string, twoFactorCode: string) {
    await api.post('login', { username, password, twoFactorCode })
    loggedIn.value = true
  }

  async function logout() {
    // The server ends the session and drops its cookie; the login screen
    // follows even when it cannot be reached.
    await api.post('logout').catch(() => {})
    loggedIn.value = false
  }

  return { loggedIn, login, logout }
})
