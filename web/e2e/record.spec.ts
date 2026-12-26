import { expect, test } from '@playwright/test';

test('a new record can be saved and traced', async ({ page }) => {
  await page.goto('/');

  await page.getByRole('button', { name: 'Dodaj rekord', exact: true }).click();
  const form = page.getByRole('form');
  await form.getByLabel('Nazwa').fill('e2e');
  await form.getByLabel('Wartość').fill('192.168.1.77');
  await form.getByRole('button', { name: 'Dodaj rekord' }).click();

  const pending = page.getByRole('region', { name: 'Niezapisane zmiany' });
  await pending.getByRole('button', { name: 'Zapisz zmiany' }).click();
  await expect(pending).toBeHidden();

  // After a reload the record comes from the backend, not from the page.
  await page.reload();
  await page.getByRole('button', { name: 'Prześledź zapytanie A o e2e.home.arpa' }).click();

  await expect(page.getByRole('heading', { name: 'Ścieżka zapytania' })).toBeVisible();
  const main = page.getByRole('main');
  await expect(main).toContainText('NOERROR');
  await expect(main).toContainText('192.168.1.77');
});
