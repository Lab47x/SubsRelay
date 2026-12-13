import { readFile } from 'node:fs/promises'
import postgres from 'postgres'
if (!process.env.DATABASE_URL) throw Error('Provide DATABASE_URL for the migration owner.')
const db = postgres(process.env.DATABASE_URL, { max: 1, prepare: false })
// The machine service (cmd/machine-service) uses 002's relay tables and keeps its secrets in 004's schema.
const files = ['001-portal.sql', '002-relay-contract.sql', '003-bridge.sql', '004-machine-service.sql']
try {
  await db`create table if not exists portal_migrations(name text primary key, installed_at timestamptz default now())`
  for (const name of files) {
    const source = await readFile(new URL('../../db/' + name, import.meta.url), 'utf8')
    await db.begin(async (tx) => {
      const marker =
        await tx`insert into portal_migrations(name) values(${name}) on conflict do nothing returning name`
      if (!marker.length) return
      await tx.unsafe(source, [], { prepare: false }).simple()
      console.log('Applied', name)
    })
  }
} finally {
  await db.end()
}
