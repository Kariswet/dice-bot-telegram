# RPG Crawler Mini App

React + TypeScript + Vite frontend for the RPG Crawler API in `../source`.

## Local preview

1. Run `npm install` once.
2. Start Vite with `npm run dev`.
3. Open the local URL with `?demo=1` to preview the UI and try the local demo encounter, for example `http://localhost:5173/?demo=1`.

Demo mode is only available in Vite development builds. It uses local in-memory state and does not call the API.

The encounter art animates hits, enemy counters, healing, victory, entry, and player death with short CSS/SVG effects. Reduced-motion preferences disable those transitions.

## Telegram Mini App

1. Copy `.env.example` to `.env.local` and set `VITE_API_URL` to the backend URL.
2. Set the same frontend origin in the backend's `APP_ALLOWED_ORIGINS` value.
3. Serve this app over HTTPS and configure its URL as the bot's Mini App in BotFather.
4. Open the app from Telegram. The frontend sends `Telegram.WebApp.initData` in the `X-Telegram-Init-Data` header for each API request.

Build the production assets with `npm run build`.
