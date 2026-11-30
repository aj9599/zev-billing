import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import AppErrorBoundary from './components/AppErrorBoundary'
import './index.css'
import './theme/theme'
import { loadLanguage, savedLanguage } from './i18n'
import { startAutoUpdate } from './utils/autoUpdate'

// Remove the "_r" marker of a fresh reload (index.html) from the address bar.
if (new URLSearchParams(window.location.search).has('_r')) {
  const u = new URL(window.location.href)
  u.searchParams.delete('_r')
  history.replaceState(history.state, '', u.toString())
}

// After an update the new version loads by itself (no cache clearing).
startAutoUpdate()

const render = () =>
  ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
      <AppErrorBoundary>
        <App />
      </AppErrorBoundary>
    </React.StrictMode>,
  )

// Texts of the saved language first, then the app (falls back to keys).
loadLanguage(savedLanguage()).then(render, render)
