import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './index.css'
import './theme/theme'
import { loadLanguage, savedLanguage } from './i18n'
import { startAutoUpdate } from './utils/autoUpdate'

// After an update the new version loads by itself (no cache clearing).
startAutoUpdate()

const render = () =>
  ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
      <App />
    </React.StrictMode>,
  )

// Texts of the saved language first, then the app (falls back to keys).
loadLanguage(savedLanguage()).then(render, render)
