import { expect, test } from '@playwright/test';

test('a new page opens at the top of the scroller it shares with the last', async ({ page }) => {
	await page.setViewportSize({ width: 360, height: 640 });
	await page.goto('/rules');
	const main = page.locator('main');
	await main.evaluate((el) => el.scrollTo(0, el.scrollHeight));
	await expect.poll(() => main.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);

	await page.locator('a.back').click();
	await expect(page).toHaveURL(/\/$/);

	expect(await main.evaluate((el) => el.scrollTop)).toBe(0);
});
