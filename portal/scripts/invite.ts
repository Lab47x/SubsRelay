import { randomBytes } from 'node:crypto'
import postgres from 'postgres'
import { z } from 'zod'
import { hash } from '../server/core'
if (!process.env.DATABASE_URL) throw Error('Provide DATABASE_URL.')
const email = z.email().parse(process.argv[2]).toLowerCase()
const sql = postgres(process.env.DATABASE_URL, { max: 1 })
try {
  const code = randomBytes(24).toString('base64url')
  await sql`insert into invitations(email,code_hash,expires_at) values(${email},${await hash(code)},now()+interval '14 days')`
  console.log('One-time Cloud invitation (14 days). Copy now and send privately.\n' + code)
} finally {
  await sql.end()
}
