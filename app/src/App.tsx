import { useEffect, useMemo, useState } from 'react'
import './App.css'

type Player = {
  telegram_id: number
  name: string
  level: number
  xp: number
  gold: number
  hp: number
  max_hp: number
  attack: number
  defense: number
  potions: number
  next_floor: number
  run: { active: boolean; floor: number; enemy_name?: string; enemy_hp?: number; enemy_max_hp?: number }
}
type GameEvent = { type: string; name?: string; floor?: number; damage?: number; hp?: number; max_hp?: number; enemy_hp?: number; enemy_max_hp?: number; xp?: number; gold?: number; level?: number; potions?: number }
type APIResponse<T> = { metadata: { status: boolean; message: string; time_execution: string }; data: T }
type Outcome = { player: Player; events: GameEvent[] }
type Action = 'start' | 'attack' | 'potion' | 'escape' | 'rest'

const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/$/, '')
const demoMode = import.meta.env.DEV && new URLSearchParams(window.location.search).get('demo') === '1'
const demoPlayer: Player = {
  telegram_id: 1001, name: 'Ari the Wayfarer', level: 3, xp: 48, gold: 126,
  hp: 38, max_hp: 45, attack: 10, defense: 4, potions: 2, next_floor: 3,
  run: { active: true, floor: 3, enemy_name: 'Goblin Scout', enemy_hp: 21, enemy_max_hp: 31 },
}

async function apiRequest<T>(path: string, initData: string, method: 'GET' | 'POST' = 'GET'): Promise<T> {
  const response = await fetch(`${API_URL}${path}`, { method, headers: { 'X-Telegram-Init-Data': initData, Accept: 'application/json' } })
  const body = (await response.json()) as APIResponse<T>
  if (!response.ok || !body.metadata?.status) throw new Error(body.metadata?.message || `Request gagal (${response.status})`)
  return body.data
}

function App() {
  const [player, setPlayer] = useState<Player | null>(null)
  const [events, setEvents] = useState<GameEvent[]>([])
  const [pending, setPending] = useState<Action | null>(null)
  const [error, setError] = useState('')
  const [initData, setInitData] = useState('')
  const [animationKey, setAnimationKey] = useState(0)

  useEffect(() => {
    if (demoMode) {
      setPlayer(demoPlayer)
      setEvents([{ type: 'dungeon_entered', name: 'Goblin Scout', floor: 3, hp: 21, max_hp: 31 }])
      return
    }
    const rawInitData = window.Telegram?.WebApp?.initData || ''
    window.Telegram?.WebApp?.ready()
    window.Telegram?.WebApp?.expand()
    setInitData(rawInitData)
    if (!rawInitData) return
    let cancelled = false
    apiRequest<Player>('/api/v1/session', rawInitData, 'POST')
      .then((nextPlayer) => { if (!cancelled) setPlayer(nextPlayer) })
      .catch((reason: unknown) => { if (!cancelled) setError(reason instanceof Error ? reason.message : 'Tidak bisa membuka sesi pemain.') })
    return () => { cancelled = true }
  }, [])

  const eventLines = useMemo(() => events.map(eventLine).filter((line): line is EventLine => line !== null), [events])
  const eventFx = useMemo(() => animationClasses(events), [events])
  const floor = player?.run.active ? player.run.floor : player?.next_floor
  const xpPercent = player ? Math.min(100, (player.xp / (player.level * 30)) * 100) : 0
  const hpPercent = player ? Math.max(0, Math.min(100, (player.hp / player.max_hp) * 100)) : 0

  async function takeAction(action: Action) {
    if (!player || pending) return
    setPending(action); setError('')
    try {
      const outcome = demoMode ? demoAction(player, action) : await apiRequest<Outcome>(actionPath(action), initData, 'POST')
      setPlayer(outcome.player); setEvents(outcome.events)
      setAnimationKey((key) => key + 1)
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : 'Aksi gagal. Coba lagi.')
    } finally { setPending(null) }
  }

  if (!player) return <main className="launch-screen"><div className="launch-mark"><RuneIcon /></div><p className="eyebrow">RPG CRAWLER</p><h1>{error ? 'Sesi belum terbuka' : demoMode ? 'Menyiapkan petualangan' : 'Buka dari Telegram'}</h1><p className="launch-copy">{error || (demoMode ? 'Memuat karakter demo…' : 'Jalankan Mini App ini dari chat bot agar karakter Telegram-mu bisa dimuat.')}</p>{error && <button className="button button-quiet" onClick={() => window.location.reload()}>Coba lagi</button>}</main>

  return (
    <main className="app-shell">
      <header className="topbar">
        <a className="brand" href="#top" aria-label="RPG Crawler home"><span className="brand-mark"><RuneIcon /></span><span><b>RPG</b><small>CRAWLER</small></span></a>
        <div className="topbar-right">{demoMode && <span className="demo-chip"><span /> DEMO MODE</span>}<span className="online-chip"><span /> SAVE SYNCED</span><div className="avatar" aria-label={`Karakter ${player.name}`}>{player.name.slice(0, 1).toUpperCase()}</div></div>
      </header>

      {error && <div className="error-banner" role="alert"><span>{error}</span><button onClick={() => setError('')} aria-label="Tutup pesan">×</button></div>}

      <section className="welcome-row" id="top"><div><p className="eyebrow"><span className="eyebrow-line" /> PETUALANGAN BERLANJUT</p><h1>Ruang yang <em>terlupakan.</em></h1><p className="subheading">Setiap langkah membawa bahaya. Setiap kemenangan membawa pulang sesuatu.</p></div><div className="floor-badge"><span className="floor-icon"><StairsIcon /></span><span><small>LANTAI BERIKUTNYA</small><b>{String(floor || 1).padStart(2, '0')}</b></span></div></section>

      <div className="game-grid">
        <section className="main-column" aria-label="Dungeon">
          <div className={`encounter-card ${player.run.active ? 'is-active' : 'is-clear'}`}>
            <div className="encounter-topline"><div className="location-label"><span className="location-dot" /> {player.run.active ? `DUNGEON · LANTAI ${String(player.run.floor).padStart(2, '0')}` : player.hp === 0 ? 'PETUALANG GUGUR' : 'DI LUAR DUNGEON'}</div><span className={`encounter-state ${player.run.active || player.hp === 0 ? 'state-danger' : 'state-safe'}`}><span /> {player.run.active ? 'MUSUH TERDETEKSI' : player.hp === 0 ? 'KARAKTER GUGUR' : 'AREA AMAN'}</span></div>
            <div className={`arena-art ${eventFx}`} key={`arena-${animationKey}`}><div className="art-grid" /><div className="art-glow" /><div className="art-rune rune-one">ᚦ</div><div className="art-rune rune-two">ᚱ</div>{player.run.active ? <EnemyArt /> : <GateArt />}<div className="art-caption"><span className="enemy-kicker">{player.run.active ? 'MUSUH LIAR' : player.hp === 0 ? 'RUN BERAKHIR' : 'JALAN DI DEPAN'}</span><h2>{player.run.active ? player.run.enemy_name : player.hp === 0 ? 'Kamu gugur' : 'Lorong sunyi'}</h2><p>{player.run.active ? 'Ia menghalangi jalanmu. Bersiap untuk bertarung.' : player.hp === 0 ? 'Bangkitkan dirimu sebelum kembali ke dungeon.' : 'Gerbang dungeon menunggu. Pulihkan diri sebelum masuk.'}</p></div><div className="encounter-number">{player.run.active ? `ENCOUNTER ${String(player.run.floor).padStart(2, '0')}` : player.hp === 0 ? 'RUN ENDED' : 'NEXT CHAMBER'}</div></div>
            {player.run.active ? <div className="enemy-health"><div className="health-heading"><span>VITALITAS MUSUH</span><b>{player.run.enemy_hp} <i>/ {player.run.enemy_max_hp} HP</i></b></div><div className="health-track enemy-track"><span style={{ width: `${Math.max(0, (player.run.enemy_hp! / player.run.enemy_max_hp!) * 100)}%` }} /></div></div> : <div className="cleared-note"><span className="cleared-check">✓</span><span><b>Siap menjelajah</b><small>Masuk untuk menghadapi musuh di lantai {player.next_floor}.</small></span></div>}
          </div>

          <div className="action-panel"><div className="action-heading"><div><p className="eyebrow">PILIH AKSIMU</p><h3>{player.run.active ? 'Giliranmu' : player.hp === 0 ? 'Bangkit dulu' : 'Perjalanan menanti'}</h3></div><span className="turn-mark">{player.run.active ? '01 / 01' : player.hp === 0 ? 'DOWN' : 'READY'}</span></div>
            {player.run.active ? <div className="action-grid">
              <button className="action-button action-primary" disabled={Boolean(pending)} onClick={() => takeAction('attack')}><span className="action-icon crossed-swords"><SwordIcon /></span><span><b>{pending === 'attack' ? 'Menyerang' : 'Serang'}</b><small>Hadapi musuh</small></span><span className="action-arrow">↗</span></button>
              <button className="action-button action-secondary" disabled={Boolean(pending) || player.potions < 1 || player.hp >= player.max_hp} onClick={() => takeAction('potion')}><span className="action-icon potion-icon"><PotionIcon /></span><span><b>Gunakan potion</b><small>{player.potions} tersisa · pulih hingga 15 HP</small></span><span className="action-key">Q</span></button>
              <button className="action-button action-retreat" disabled={Boolean(pending)} onClick={() => takeAction('escape')}><span className="action-icon retreat-icon"><DoorIcon /></span><span><b>Mundur</b><small>Tinggalkan dungeon</small></span><span className="action-key">ESC</span></button>
            </div> : player.hp === 0 ? <div className="action-grid safe-actions">
              <button className="action-button action-primary" disabled={Boolean(pending)} onClick={() => takeAction('rest')}><span className="action-icon rest-icon"><HeartIcon /></span><span><b>{pending === 'rest' ? 'Bangkit…' : 'Bangkit'}</b><small>Kembali dengan 1 HP · tanpa biaya</small></span><span className="action-arrow">↗</span></button>
              <button className="action-button action-secondary" disabled={Boolean(pending) || player.potions < 1} onClick={() => takeAction('potion')}><span className="action-icon potion-icon"><PotionIcon /></span><span><b>Gunakan potion</b><small>{player.potions} tersisa · pulih hingga 15 HP</small></span><span className="action-key">Q</span></button>
            </div> : <div className="action-grid safe-actions">
              <button className="action-button action-primary" disabled={Boolean(pending)} onClick={() => takeAction('start')}><span className="action-icon crossed-swords"><StairsIcon /></span><span><b>{pending === 'start' ? 'Membuka gerbang' : 'Masuk dungeon'}</b><small>Turun ke lantai {player.next_floor}</small></span><span className="action-arrow">↗</span></button>
              <button className="action-button action-secondary" disabled={Boolean(pending) || player.hp >= player.max_hp || player.gold < 5} onClick={() => takeAction('rest')}><span className="action-icon rest-icon"><MoonIcon /></span><span><b>Beristirahat</b><small>Pulihkan HP penuh · 5 gold</small></span><span className="action-key">5 G</span></button>
            </div>}{pending && <p className="action-progress" aria-live="polite">{pending === 'attack' ? 'Menyerang…' : pending === 'potion' ? 'Memakai potion…' : pending === 'escape' ? 'Mundur…' : pending === 'rest' ? 'Beristirahat…' : 'Membuka…'}</p>}
          </div>
        </section>

        <aside className="side-column" aria-label="Status karakter">
          <section className="character-card"><div className="card-heading"><div><p className="eyebrow">PETUALANG</p><h3>Karakter</h3></div><span className="more-mark">···</span></div>
            <div className="character-identity"><div className={`character-portrait ${eventFx}`} key={`portrait-${animationKey}`}><PortraitIcon /></div><div className="character-name"><b>{player.name}</b><span>{player.hp === 0 ? 'GUGUR' : 'PEJALAN LORONG'}</span></div><span className="level-tag">LVL {String(player.level).padStart(2, '0')}</span></div>
            <div className="xp-row"><span>Pengalaman</span><b>{player.xp} <i>/ {player.level * 30} XP</i></b></div><div className="health-track xp-track"><span style={{ width: `${xpPercent}%` }} /></div>
            <div className="character-health"><div className="health-heading"><span><HeartIcon /> VITALITAS</span><b>{player.hp} <i>/ {player.max_hp}</i></b></div><div className="health-track player-track"><span style={{ width: `${hpPercent}%` }} /></div></div>
            <div className="stat-grid"><div className="stat-cell"><span className="stat-symbol stat-attack"><SwordIcon /></span><span><small>SERANGAN</small><b>{String(player.attack).padStart(2, '0')}</b></span></div><div className="stat-cell"><span className="stat-symbol stat-defense"><ShieldIcon /></span><span><small>PERTAHANAN</small><b>{String(player.defense).padStart(2, '0')}</b></span></div></div>
            <div className="inventory-row"><div><span className="inventory-icon gold-icon">◉</span><span><small>GOLD</small><b>{player.gold.toLocaleString('id-ID')}</b></span></div><div><span className="inventory-icon potion-small"><PotionIcon /></span><span><small>POTION</small><b>{player.potions} <i>botol</i></b></span></div></div>
          </section>

          <section className="journal-card"><div className="card-heading"><div><p className="eyebrow">CATATAN RUN</p><h3>Peristiwa terakhir</h3></div><span className="journal-mark"><BookIcon /></span></div>
            <div className="event-list" aria-live="polite">{eventLines.length ? eventLines.slice(-4).map((line, index) => <div className={`event-line ${line.tone}`} key={`${line.title}-${index}`}><span className="event-bullet">{line.symbol}</span><div><b>{line.title}</b><small>{line.detail}</small></div></div>) : <p className="empty-journal">Belum ada peristiwa. Petualanganmu akan tercatat di sini.</p>}</div>
            <div className="journal-footer"><span /> CATATAN TERSIMPAN OTOMATIS</div>
          </section>
        </aside>
      </div>
      <footer className="app-footer"><span>RPG CRAWLER</span><span>JANGAN PERCAYA PADA KEHENINGAN.</span><span>V. 0.1</span></footer>
    </main>
  )
}

type EventLine = { title: string; detail: string; tone: string; symbol: string }
function actionPath(action: Action) { return action === 'start' ? '/api/v1/dungeon/start' : `/api/v1/actions/${action}` }
function eventLine(event: GameEvent): EventLine | null {
  switch (event.type) {
    case 'dungeon_entered': return { title: `${event.name} menghadang`, detail: `Kamu tiba di lantai ${event.floor}.`, tone: 'tone-warning', symbol: '!' }
    case 'run_active': return { title: 'Pertarungan berlanjut', detail: `${event.name} masih bertahan.`, tone: 'tone-warning', symbol: '!' }
    case 'attack_hit': return { title: 'Serangan mengenai sasaran', detail: `${event.name}: −${event.damage} HP.`, tone: 'tone-action', symbol: '↗' }
    case 'enemy_counter': return { title: 'Musuh membalas', detail: `Kamu menerima ${event.damage} damage.`, tone: 'tone-warning', symbol: '!' }
    case 'enemy_defeated': return { title: 'Musuh dikalahkan', detail: `+${event.xp} XP · +${event.gold} gold.`, tone: 'tone-success', symbol: '✓' }
    case 'level_up': return { title: `Naik ke level ${event.level}`, detail: 'Stat meningkat dan HP pulih penuh.', tone: 'tone-success', symbol: '✦' }
    case 'next_floor': return { title: 'Jalan terbuka', detail: `Lantai ${event.floor} menunggu.`, tone: 'tone-neutral', symbol: '›' }
    case 'player_died': return { title: 'Kamu gugur', detail: `HP 0 · progres lantai ${event.floor}. Bangkit gratis dengan tombol di atas.`, tone: 'tone-warning', symbol: '×' }
    case 'player_dead': return { title: 'Karakter masih gugur', detail: 'Bangkit dulu sebelum masuk dungeon.', tone: 'tone-warning', symbol: '×' }
    case 'revived': return { title: 'Kamu bangkit', detail: 'HP kembali ke 1 tanpa biaya.', tone: 'tone-heal', symbol: '+' }
    case 'potion_used': return { title: 'Potion digunakan', detail: `Pulih ${event.damage} HP. Sisa ${event.potions}.`, tone: 'tone-heal', symbol: '+' }
    case 'escaped': return { title: 'Berhasil mundur', detail: `Kamu kembali ke lantai ${event.floor}.`, tone: 'tone-neutral', symbol: '↙' }
    case 'rested': return { title: 'Istirahat selesai', detail: 'HP pulih penuh · −5 gold.', tone: 'tone-heal', symbol: '+' }
    case 'no_dungeon': return { title: 'Tidak ada musuh', detail: 'Masuk dungeon untuk memulai encounter.', tone: 'tone-neutral', symbol: '·' }
    case 'no_potion': return { title: 'Potion habis', detail: 'Tidak ada potion yang tersisa.', tone: 'tone-neutral', symbol: '·' }
    case 'full_hp': return { title: 'Vitalitas penuh', detail: 'Kamu tidak perlu memulihkan HP.', tone: 'tone-neutral', symbol: '·' }
    case 'not_in_dungeon': return { title: 'Sudah di luar dungeon', detail: 'Tidak ada pertarungan untuk ditinggalkan.', tone: 'tone-neutral', symbol: '·' }
    case 'cannot_rest_in_dungeon': return { title: 'Belum aman', detail: 'Mundur dulu sebelum beristirahat.', tone: 'tone-warning', symbol: '!' }
    case 'not_enough_gold': return { title: 'Gold tidak cukup', detail: 'Istirahat membutuhkan 5 gold.', tone: 'tone-neutral', symbol: '·' }
    default: return null
  }
}

function animationClasses(events: GameEvent[]): string {
  const classes = new Set<string>()
  for (const event of events) {
    if (event.type === 'attack_hit') classes.add('fx-strike')
    if (event.type === 'enemy_counter') classes.add('fx-counter')
    if (event.type === 'potion_used' || event.type === 'rested' || event.type === 'revived') classes.add('fx-heal')
    if (event.type === 'enemy_defeated') classes.add('fx-victory')
    if (event.type === 'dungeon_entered') classes.add('fx-enter')
    if (event.type === 'player_died') classes.add('fx-death')
  }
  return [...classes].join(' ')
}

function demoAction(player: Player, action: Action): Outcome {
  const next = structuredClone(player)
  const events: GameEvent[] = []
  if (action === 'start' && !next.run.active) {
    if (next.hp <= 0) {
      events.push({ type: 'player_dead' })
    } else {
      const names = ['Cave Rat', 'Moss Slime', 'Goblin Scout', 'Crypt Bat']
      const name = names[Math.min(names.length - 1, next.next_floor - 1)]
      const hp = 14 + next.next_floor * 4
      next.run = { active: true, floor: next.next_floor, enemy_name: name, enemy_hp: hp, enemy_max_hp: hp }
      events.push({ type: 'dungeon_entered', name, floor: next.run.floor, hp, max_hp: hp })
    }
  } else if (action === 'attack' && next.run.active) {
    const damage = next.attack + Math.floor(Math.random() * 4)
    next.run.enemy_hp = Math.max(0, next.run.enemy_hp! - damage)
    events.push({ type: 'attack_hit', name: next.run.enemy_name, damage })
    if (next.run.enemy_hp <= 0) {
      const gold = 8 + next.run.floor * 4; const xp = 10 + next.run.floor * 5
      next.gold += gold; next.xp += xp
      events.push({ type: 'enemy_defeated', name: next.run.enemy_name, gold, xp })
      next.run = { active: false, floor: 0 }; next.next_floor += 1
      events.push({ type: 'next_floor', floor: next.next_floor })
    } else {
      const damageTaken = Math.max(1, 3 + Math.floor(next.run.floor / 2) - next.defense)
      next.hp -= damageTaken
      if (next.hp <= 0) {
        next.hp = 0; next.run = { active: false, floor: 0 }; next.next_floor = Math.max(1, next.next_floor - 1)
        events.push({ type: 'enemy_counter', name: player.run.enemy_name, damage: damageTaken, hp: 0, max_hp: next.max_hp }, { type: 'player_died', floor: next.next_floor })
      } else {
        events.push({ type: 'enemy_counter', name: next.run.enemy_name, damage: damageTaken, hp: next.hp, max_hp: next.max_hp })
      }
    }
  } else if (action === 'potion' && next.potions > 0 && next.hp < next.max_hp) {
    const healed = Math.min(15, next.max_hp - next.hp)
    next.hp += healed; next.potions -= 1
    events.push({ type: 'potion_used', damage: healed, potions: next.potions })
    if (next.run.active) {
      const damageTaken = Math.max(1, 3 + Math.floor(next.run.floor / 2) - next.defense)
      next.hp -= damageTaken
      if (next.hp <= 0) {
        next.hp = 0; next.run = { active: false, floor: 0 }; next.next_floor = Math.max(1, next.next_floor - 1)
        events.push({ type: 'enemy_counter', name: player.run.enemy_name, damage: damageTaken, hp: 0, max_hp: next.max_hp }, { type: 'player_died', floor: next.next_floor })
      } else {
        events.push({ type: 'enemy_counter', name: next.run.enemy_name, damage: damageTaken, hp: next.hp, max_hp: next.max_hp })
      }
    }
  } else if (action === 'escape' && next.run.active) {
    next.run = { active: false, floor: 0 }; next.next_floor = Math.max(1, next.next_floor - 1)
    events.push({ type: 'escaped', floor: next.next_floor })
  } else if (action === 'rest' && !next.run.active && next.hp <= 0) {
    next.hp = 1; events.push({ type: 'revived' })
  } else if (action === 'rest' && !next.run.active && next.gold >= 5 && next.hp < next.max_hp) {
    next.gold -= 5; next.hp = next.max_hp; events.push({ type: 'rested' })
  }
  return { player: next, events }
}

function RuneIcon() { return <svg viewBox="0 0 32 32" aria-hidden="true"><path d="M16 3 27 9v14l-11 6L5 23V9L16 3Z" /><path d="M12 21V11l8 10V11" /></svg> }
function StairsIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 19h5v-4h5v-4h5V7h3" /><path d="M16 4h5v5" /></svg> }
function SwordIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m14.5 6.5 3-3 4 4-3 3M4 20l6.5-6.5M8 8l8 8M6.5 10.5l7-7 7 7-7 7-7-7ZM3 21l2-5 3 3-5 2Z" /></svg> }
function PotionIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 3h6M10 3v5l-5 8a4 4 0 0 0 3.4 6h7.2a4 4 0 0 0 3.4-6l-5-8V3" /><path d="M7 15h10M10 18h.01M14 17h.01" /></svg> }
function DoorIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 21V4l13-2v19M4 21h16M13 12h.01M17 5l3 1v15" /></svg> }
function MoonIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M19.5 15.5A8 8 0 0 1 8.5 4.5 8.5 8.5 0 1 0 19.5 15.5Z" /><path d="m17 3 .5 1.5L19 5l-1.5.5L17 7l-.5-1.5L15 5l1.5-.5L17 3Z" /></svg> }
function HeartIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20.8 8.8c0 5.1-8.8 11-8.8 11s-8.8-5.9-8.8-11a4.6 4.6 0 0 1 8.8-1.7 4.6 4.6 0 0 1 8.8 1.7Z" /></svg> }
function ShieldIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Z" /><path d="m9 12 2 2 4-4" /></svg> }
function BookIcon() { return <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v17H6.5A2.5 2.5 0 0 1 4 17.5v-12Z" /><path d="M4 17.5A2.5 2.5 0 0 1 6.5 15H20M8 7h8M8 10h6" /></svg> }
function PortraitIcon() { return <svg viewBox="0 0 80 80" aria-hidden="true"><circle cx="40" cy="40" r="38" /><path d="M20 64c2-12 9-18 20-18s18 6 20 18" /><path d="M24 35c0-14 7-22 17-22 11 0 17 8 16 22l-3 8H28l-4-8Z" /><path d="m27 31 10-10 8 7 8-5" /><path d="M35 37h.1M47 37h.1" /></svg> }
function EnemyArt() { return <svg className="enemy-art" viewBox="0 0 360 250" aria-hidden="true"><ellipse cx="180" cy="226" rx="111" ry="16" className="enemy-shadow" /><path className="enemy-tail" d="M245 171c42 12 64 36 84 24 12-8 5-23-7-23" /><path className="enemy-body" d="M91 173c-5-41 27-81 74-87 37-4 66 11 79 40 8 18 8 47-5 68l-43 21-79-7-26-35Z" /><path className="enemy-ear" d="m128 99-8-43c-2-11 8-16 16-7l30 32M210 93l12-36c3-10 15-9 16 2l2 46" /><path className="enemy-belly" d="M127 173c17 13 55 17 82 1l13 28-32 13-63-10-16-17Z" /><path className="enemy-eye" d="M209 128c8-5 17 0 17 8-7 6-17 3-17-8Z" /><circle className="enemy-glint" cx="219" cy="132" r="2.3" /><path className="enemy-snout" d="m225 147 23 7-17 12-18-9 12-10Z" /><path className="enemy-whisker" d="m224 161 43-8m-45 13 39 8" /><path className="enemy-claw" d="m126 198-9 18m22-16-3 19m82-20 8 17m-23-13 3 18" /></svg> }
function GateArt() { return <svg className="gate-art" viewBox="0 0 320 250" aria-hidden="true"><path d="M74 227V105a86 86 0 0 1 172 0v122" /><path d="M93 227V107a67 67 0 0 1 134 0v120M113 227V109a47 47 0 0 1 94 0v118" /><path d="M60 227h200M135 227v-57a25 25 0 0 1 50 0v57" /><path d="m160 72 5 13 13 5-13 5-5 13-5-13-13-5 13-5 5-13Z" /></svg> }

declare global { interface Window { Telegram?: { WebApp?: { initData: string; ready: () => void; expand: () => void } } } }

export default App
