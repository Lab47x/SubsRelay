import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

// The username step after sign-in, on the built portal so it posts through fetch instead of the demo.
const dist = fileURLToPath(new URL('../dist/', import.meta.url))

async function open(page: Page, proposed: string) {
  const requests: unknown[] = []
  await page.route('**/machines', (route) => route.fulfill({ path: dist + 'app.html' }))
  await page.route('**/assets/**', (route) =>
    route.fulfill({ path: dist + new URL(route.request().url()).pathname.slice(1) }),
  )
  await page.route('**/api/session', (route) => route.fulfill({ json: { stage: 'setup', proposed } }))
  await page.route('**/api/profile', (route) => {
    requests.push(route.request().postDataJSON())
    return route.fulfill({ json: { handle: 'casey-1234' } })
  })
  await page.goto('/machines')
  await expect(page.getByRole('heading', { name: 'Confirm your username' })).toBeVisible()
  return requests
}

test('a proposed username with capitals is shown and sent in lowercase', async ({ page }) => {
  const requests = await open(page, 'Casey')
  await expect(page.getByLabel('Username')).toHaveValue('casey')
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect.poll(() => requests).toEqual([{ name: 'casey' }])
})

test('a username filled without an input event is lowercased before it is sent', async ({ page }) => {
  const requests = await open(page, 'Casey')
  await page.getByLabel('Username').evaluate((input: HTMLInputElement) => {
    input.value = 'Casey-2'
  })
  await page.getByRole('button', { name: 'Continue' }).click()
  await expect.poll(() => requests).toEqual([{ name: 'casey-2' }])
})
