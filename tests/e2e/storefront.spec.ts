import { test, expect } from '@playwright/test';

test.describe('Enterprise Storefront E2E', () => {
  test('renders catalog with self-hosted SVGs, filters, variant reactivity, and specs modal', async ({ page }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(err.message));

    await page.goto('/');

    // Accessible heading hierarchy & storefront hero.
    await expect(page.getByRole('heading', { level: 1, name: /Enterprise Catalog/i })).toBeVisible();
    await expect(page.locator('#catalogGrid .card').first()).toBeVisible();

    // Every product image must load cleanly (self-hosted SVGs, zero broken external images).
    const brokenImages = await page.evaluate(() => {
      const imgs = Array.from(document.querySelectorAll('#catalogGrid img')) as HTMLImageElement[];
      return imgs.filter((img) => !img.complete || img.naturalWidth === 0).map((img) => img.src);
    });
    expect(brokenImages).toEqual([]);

    // Category filter narrows catalog cleanly.
    await page.getByLabel('Filter by category').selectOption('audio');
    await expect(page.locator('#catalogGrid .card')).toHaveCount(2);

    // Clear category filter and search for Nordic keyboard.
    await page.getByLabel('Filter by category').selectOption('');
    await page.getByLabel('Search products').fill('Nordic');
    await expect(page.locator('#catalogGrid .card')).toHaveCount(2);

    // Reactive variant selector updates displayed price & stock.
    const riserCard = page.locator('#catalogGrid .card', { hasText: 'Monitor Riser' });
    await expect(riserCard).toBeVisible();
    const variantSelect = riserCard.locator('select');
    const beforePrice = await riserCard.locator('.price').textContent();
    await variantSelect.selectOption({ index: 1 });
    const afterPrice = await riserCard.locator('.price').textContent();
    expect(afterPrice).not.toEqual(beforePrice);

    // Open Product Details modal -> verify native JSON specs and reviews.
    await page.getByLabel('Search products').fill('Aether Studio');
    const aetherCard = page.locator('#catalogGrid .card', { hasText: 'Aether Studio' });
    await aetherCard.getByRole('button', { name: /Specs & Reviews/i }).click();
    const modal = page.getByRole('dialog');
    await expect(modal).toBeVisible();
    await expect(modal.getByText(/Technical Specifications/i)).toBeVisible();
    await expect(modal.locator('.spec-box').first()).toBeVisible();
    await expect(modal.getByText(/Customer Reviews/i)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(modal).not.toBeVisible();

    expect(pageErrors).toEqual([]);
  });

  test('completes full VIP/B2B journey: login, gift card lookup, checkout, gift card pay, loyalty redeem, B2B quote convert, and Bearer logout', async ({ page }) => {
    await page.goto('/');

    // Check seeded gift card balance before signing in.
    await page.getByLabel('Lookup gift card balance').fill('GIFT-VIP-100');
    await page.getByRole('button', { name: 'Check Balance' }).click();
    await expect(page.locator('#toast')).toContainText('GIFT-VIP-100');
    await expect(page.locator('#toast')).toContainText('$100.00');

    // Sign in as Demo VIP / B2B Customer (Alice).
    await page.getByRole('button', { name: /Demo VIP \/ B2B/i }).click();
    await expect(page.locator('#userBadge')).toContainText('alice');
    await expect(page.locator('#accountWorkspace')).toBeVisible();

    // Loyalty wallet & B2B portal render for Alice.
    await expect(page.locator('#loyaltySummary')).toContainText('VIP TIER');
    await expect(page.locator('#b2bSummary')).toContainText('Acme Design Studio');
    await expect(page.locator('#b2bSummary')).toContainText('QT-2026-DEMO02');

    // Add an affordable item (Terra Bottle, $38) to cart and place an idempotent order.
    await page.getByLabel('Search products').fill('Terra Vacuum');
    const bottleCard = page.locator('#catalogGrid .card', { hasText: 'Terra Vacuum' });
    await expect(bottleCard).toBeVisible();
    await bottleCard.getByRole('button', { name: 'Add to Cart' }).click();
    await expect(page.locator('#cartCount')).toHaveText('1');

    // Open cart drawer and place order.
    await page.getByRole('button', { name: /Cart \(1\)/ }).click();
    await expect(page.locator('#cartDrawer')).toHaveClass(/open/);
    await page.getByRole('button', { name: /Place Order/i }).click();
    await expect(page.locator('#toast')).toContainText(/Order ORD-.* placed/);

    // Pay the newly created pending_payment order using GIFT-VIP-100.
    const payWithGCBtn = page.locator('#ordersList').getByRole('button', { name: 'Apply Gift Card' }).first();
    await expect(payWithGCBtn).toBeVisible();
    await payWithGCBtn.click();
    await expect(page.locator('#toast')).toContainText(/Redeemed \$/);

    // Redeem 500 loyalty points into a store-credit gift card.
    await page.getByRole('button', { name: /Redeem 500 pts/i }).click();
    await expect(page.locator('#toast')).toContainText(/Issued store credit gift card LOY-/);

    // Convert seeded approved B2B RFQ (QT-2026-DEMO02) into a live B2B Net Terms order.
    const convertBtn = page.locator('#b2bSummary').getByRole('button', { name: 'Convert to Order' }).first();
    await expect(convertBtn).toBeVisible();
    await convertBtn.click();
    await expect(page.locator('#toast')).toContainText(/Converted quote to B2B Order ORD-/);

    // Sign out (revokes Bearer session server-side via Gosaz v0.7.0 POST /api/auth/logout).
    await page.getByRole('button', { name: 'Logout' }).click();
    await expect(page.locator('#userBadge')).toHaveText('Guest');
    await expect(page.locator('#accountWorkspace')).toBeHidden();
  });
});
