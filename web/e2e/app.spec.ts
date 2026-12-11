import { expect, test } from '@playwright/test'

// The demo store is shared, so every test starts from a reset.
test.beforeEach(async ({ page, request }) => {
  await request.post('/api/reset')
  await page.goto('/')
})

test('loads the demo scenario with passes', async ({ page }) => {
  await expect(page.getByRole('heading', { name: /Satellite Pass Planner/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /^ISS \(ZARYA\) #25544/ })).toBeVisible()
  await expect(page.getByTestId('pass-row').first()).toBeVisible()
  expect(await page.getByTestId('pass-row').count()).toBeGreaterThan(20)
  await expect(page.getByTestId('timeline-bar').first()).toBeVisible()
})

test('adding a ground station creates passes for it', async ({ page }) => {
  await page.getByRole('tab', { name: 'Stations' }).click()
  const form = page.getByRole('form', { name: 'Add station' })
  await form.getByLabel('Name').fill('Cape Town')
  await form.getByLabel('Lat °').fill('-33.92')
  await form.getByLabel('Lon °').fill('18.42')
  await form.getByRole('button', { name: 'Add station' }).click()
  await expect(page.getByText('Cape Town').first()).toBeVisible()

  await page.getByLabel('Filter by station').selectOption({ label: 'Cape Town' })
  await expect(page.getByTestId('pass-row').first()).toContainText('Cape Town')
})

test('selecting a pass highlights it in the table, timeline and map', async ({ page }) => {
  const row = page.getByTestId('pass-row').first()
  await row.click()
  await expect(row).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator('[data-testid=timeline-bar][aria-selected=true]')).toHaveCount(1)
  await expect(page.getByTestId('map')).toHaveAttribute('data-selected', /^pass:/)
})

test('generates a plan with scheduled or rejected requests', async ({ page }) => {
  await page.getByRole('tab', { name: 'Plan' }).click()
  await page.getByRole('button', { name: 'Generate plan' }).click()
  await expect(page.getByTestId('plan-summary')).toContainText('of 3 scheduled')
  await expect(page.getByTestId('plan-row')).toHaveCount(3)
})
