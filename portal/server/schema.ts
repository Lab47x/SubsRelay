import { pgTable, text, boolean, timestamp } from 'drizzle-orm/pg-core'

const base = () => ({
  id: text('id').primaryKey(),
  createdAt: timestamp('createdAt', { withTimezone: true }).notNull().defaultNow(),
  updatedAt: timestamp('updatedAt', { withTimezone: true }).notNull().defaultNow(),
})
export const user = pgTable('user', {
  ...base(),
  name: text('name').notNull(),
  email: text('email').notNull().unique(),
  emailVerified: boolean('emailVerified').notNull().default(false),
  image: text('image'),
})
const owner = () =>
  text('userId')
    .notNull()
    .references(() => user.id, { onDelete: 'cascade' })
export const session = pgTable('session', {
  ...base(),
  userId: owner(),
  token: text('token').notNull().unique(),
  expiresAt: timestamp('expiresAt', { withTimezone: true }).notNull(),
  ipAddress: text('ipAddress'),
  userAgent: text('userAgent'),
})
export const account = pgTable('account', {
  ...base(),
  userId: owner(),
  accountId: text('accountId').notNull(),
  providerId: text('providerId').notNull(),
  accessToken: text('accessToken'),
  refreshToken: text('refreshToken'),
  idToken: text('idToken'),
  scope: text('scope'),
  password: text('password'),
  accessTokenExpiresAt: timestamp('accessTokenExpiresAt', { withTimezone: true }),
  refreshTokenExpiresAt: timestamp('refreshTokenExpiresAt', { withTimezone: true }),
})
export const verification = pgTable('verification', {
  ...base(),
  identifier: text('identifier').notNull(),
  value: text('value').notNull(),
  expiresAt: timestamp('expiresAt', { withTimezone: true }).notNull(),
})
