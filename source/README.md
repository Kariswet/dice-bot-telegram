# RPG Crawler Telegram Bot

Telegram group bot MVP for a turn-based dungeon crawler. Each Telegram account has an individual character and a dungeon run that is saved in MongoDB, so a player can return after leaving the chat.

## Code boundaries

- `game/` contains RPG state and deterministic game rules. It has no Telegram or database dependency and returns structured events.
- `service/` coordinates game actions with a player repository.
- `repository/` stores and loads player records from MongoDB.
- `controller/` handles Telegram updates and renders game events as chat messages.

An HTTP API or Telegram Mini App can call the same game service and render the same player/event data without moving game rules into that client.

## Run locally

1. Create a bot with [@BotFather](https://t.me/BotFather).
2. Copy `.env.example` to `.env` and set `TELEGRAM_BOT_TOKEN`, `MONGODB_SRV`, and `MONGODB_NAME`.
3. Run `go mod download` and `go run .` from this directory. The Telegram bot and HTTP API start together.
4. Send `/start` in Telegram or call `POST /api/v1/session` from the Mini App to create a character.

## App API

The API listens on `API_ADDR` (default `:8080`). `GET /health` is public. The API routes below require the raw `Telegram.WebApp.initData` string in the `X-Telegram-Init-Data` header. The backend verifies Telegram's HMAC and rejects data older than 24 hours. The Mini App must send `Telegram.WebApp.initData`, not `initDataUnsafe`.

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/session` | Validate Mini App identity and create/resume the player's character |
| `GET` | `/api/v1/player` | Get character and active dungeon state |
| `POST` | `/api/v1/dungeon/start` | Start or resume the current encounter |
| `POST` | `/api/v1/actions/attack` | Attack the enemy |
| `POST` | `/api/v1/actions/potion` | Use a potion |
| `POST` | `/api/v1/actions/escape` | Leave the dungeon |
| `POST` | `/api/v1/actions/rest` | Restore HP outside the dungeon |

Responses use `{ "metadata": { "status", "message", "time_execution" }, "data": ... }`. Action data contains the updated `player` and structured `events`, so the client can render the same game state without parsing Telegram text. Set `APP_ALLOWED_ORIGINS` to a comma-separated list when the app is hosted on a different origin. Swagger UI is available at `/swagger/index.html`; regenerate its files with `go run github.com/swaggo/swag/cmd/swag init -g main.go -d . -o docs --parseDependency --parseInternal`.

Authentication follows Telegram's [Mini App initData validation](https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app) procedure.

## Commands

- `/hero` shows level, XP, stats, inventory, and run status.
- `/dungeon` enters the next floor or shows the active encounter.
- `/attack` deals damage; a surviving enemy attacks back.
- `/potion` restores up to 15 HP. An enemy gets its turn if the player is in a dungeon.
- `/escape` leaves the dungeon and moves floor progress back by one.
- `/rest` restores full HP outside the dungeon for 5 gold.
- `/help` shows the command list.

Enemies and rewards scale by floor. Defeating enemies grants XP and gold; each 30 XP per current level grants a level, higher stats, and full HP. The bot stores one player document per Telegram user in the `rpg_players` MongoDB collection.

If combat reduces HP to zero, the player dies, the active encounter ends, and floor progress falls back by one. `/rest` can revive a dead player to 1 HP for free; another `/rest` restores full HP for 5 gold. A potion can also revive a dead player if one is available.

Run unit tests with `go test ./...`. Never commit `.env` or bot tokens.
