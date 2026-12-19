import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

// Exercise the built portal so sign-up goes through fetch instead of the local demo.
const dist = fileURLToPath(new URL('../dist/', import.meta.url))
const password = 'Aa7!'.repeat(3)

async function captureSignup(page: Page, status = 200) {
  const requests: unknown[] = []
  await page.route('**/api/auth/sign-up/email', (route) => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ status, json: status === 200 ? {} : { message: '  ' } })
  })
  return requests
}

test.beforeEach(async ({ page }) => {
  await page.route('**/sign-up', (route) => route.fulfill({ path: dist + 'app.html' }))
  await page.route('**/assets/**', (route) =>
    route.fulfill({ path: dist + new URL(route.request().url()).pathname.slice(1) }),
  )
  await page.route('**/api/session', (route) => route.fulfill({ json: { stage: 'guest' } }))
  await page.goto('/sign-up')
  await page.getByLabel('Email address').fill('casey@example.com')
  await page.getByLabel('Password').fill(password)
})

test('a capitalized username and a 12-character password submit once', async ({ page }) => {
  const requests = await captureSignup(page)
  const username = page.getByLabel('Username')
  await username.pressSequentially('Casey')
  await expect(username).toHaveValue('casey')
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Check your inbox' })).toBeVisible()
  expect(requests).toEqual([expect.objectContaining({ name: 'casey', password })])
})

test('a capital or space typed inside the username keeps the caret in place', async ({ page }) => {
  const username = page.getByLabel('Username')
  const caret = () => username.evaluate((input: HTMLInputElement) => [input.value, input.selectionStart])
  await username.fill('sey')
  await username.press('Home')
  await username.pressSequentially('CA')
  expect(await caret()).toEqual(['casey', 2])
  await username.press('Home')
  await username.pressSequentially(' ')
  expect(await caret()).toEqual(['casey', 0])
})

test('invalid entries focus the right field, then allow a corrected submission', async ({ page }) => {
  const requests = await captureSignup(page)
  const username = page.getByLabel('Username')
  const create = page.getByRole('button', { name: 'Create account' })
  await username.fill('Ad-Min')
  await create.click()
  await expect(username).toBeFocused()
  await expect(username).toHaveAttribute('aria-invalid', 'true')
  await expect(username).toHaveAccessibleDescription(/reserved/i)
  await expect(page.getByRole('alert')).toContainText(/username/i)
  await username.fill('Casey-7')
  await expect(page.getByRole('alert')).toHaveCount(0)
  const secret = page.getByLabel('Password')
  await expect(secret).toHaveValue(password)
  await secret.fill(password.slice(1))
  await create.click()
  await expect(secret).toBeFocused()
  await expect(page.getByRole('alert')).toContainText(/password.*12/i)
  expect(requests).toHaveLength(0)
  await secret.fill(password)
  await secret.press('Enter')
  await expect(page.getByRole('heading', { name: 'Check your inbox' })).toBeVisible()
  expect(requests).toHaveLength(1)
})

test('silent autofill survives blur and empty server errors have a fallback', async ({ page }) => {
  const requests = await captureSignup(page, 503)
  const username = page.getByLabel('Username')
  await username.focus()
  await username.evaluate((input: HTMLInputElement) => {
    input.value = 'Taylor'
  })
  await username.press('Tab')
  await expect(username).toHaveValue('taylor')
  // A manager may also fill the field without ever focusing it.
  await username.evaluate((input: HTMLInputElement) => {
    input.value = 'Taylor-2'
  })
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('alert')).toContainText(/try again/i)
  expect(requests).toEqual([expect.objectContaining({ name: 'taylor-2', password })])
})

test('invalid email and overlong passwords are flagged without truncating the password', async ({ page }) => {
  const requests = await captureSignup(page)
  const email = page.getByLabel('Email address')
  const secret = page.getByLabel('Password')
  const create = page.getByRole('button', { name: 'Create account' })
  await page.getByLabel('Username').fill('Casey')
  await email.fill('casey@')
  await create.click()
  await expect(email).toBeFocused()
  await expect(page.getByRole('alert')).toContainText(/email address/i)
  await email.fill('casey@example.com')
  const longest = 'Aa7!'.repeat(32)
  await secret.fill(longest + 'a')
  await create.click()
  await expect(secret).toBeFocused()
  await expect(page.getByRole('alert')).toContainText(/password.*128/i)
  expect(requests).toEqual([])
  await secret.fill(longest)
  await create.click()
  await expect(page.getByRole('heading', { name: 'Check your inbox' })).toBeVisible()
  expect(requests).toEqual([expect.objectContaining({ password: longest })])
})
