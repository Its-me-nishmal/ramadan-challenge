// Starts the mock API (4010) and Vite dev (proxying /v1 + /mock to it). Ctrl+C stops both.
import { spawn } from 'node:child_process'
const env = { ...process.env, MOCK_PORT: '4010', VITE_API_TARGET: 'http://localhost:4010' }
const a = spawn('node', ['mock/server.mjs'], { stdio: 'inherit', env })
const b = spawn('npx', ['vite', '--host'], { stdio: 'inherit', env })
const stop = () => { a.kill(); b.kill() }
process.on('SIGINT', stop); process.on('SIGTERM', stop)
b.on('exit', stop); a.on('exit', stop)
