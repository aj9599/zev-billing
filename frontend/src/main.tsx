import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './index.css'
import './theme/theme'
import { loadLanguage, savedLanguage } from './i18n'

const render = () =>
  ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
      <App />
    </React.StrictMode>,
  )

// Texts of the saved language first, then the app (falls back to keys).
loadLanguage(savedLanguage()).then(render, render)
