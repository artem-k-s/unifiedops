import { expect, test } from '@playwright/test';

test('signs in, filters agents by organization, and signs out', async ({ page }) => {
  const password = process.env.UNIFIEDOPS_TEST_PASSWORD;
  expect(Boolean(password), 'Set UNIFIEDOPS_TEST_PASSWORD and load the integration fixtures').toBe(true);

  await page.goto('/login');
  await page.getByLabel('Username').fill('js-test-admin');
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign In' }).click();
  await expect(page).toHaveURL(/\/$/);

  const eastAgent = page.getByRole('cell', { name: 'js-east-agent' });
  const westAgent = page.getByRole('cell', { name: 'js-west-agent' });
  await expect(eastAgent).toBeVisible();
  await expect(westAgent).toBeVisible();

  const organization = page.getByLabel('Organization', { exact: true });
  await organization.selectOption({ label: 'JS East' });
  await expect(westAgent).toHaveCount(0);
  await expect(eastAgent).toBeVisible();

  await page.getByRole('button', { name: 'js-test-admin' }).click();
  await page.getByRole('button', { name: 'Logout' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.goto('/agents');
  await expect(page).toHaveURL(/\/login$/);
});
