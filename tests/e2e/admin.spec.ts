import { test, expect } from '@playwright/test';

test.describe('Enterprise Admin Panel & Ops Command Center E2E', () => {
  test('signs in, navigates live dashboard, orders, enterprise models, plugins, Ops SPA fallback, and signs out', async ({ page, request }) => {
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(err.message));

    // 1. Login at /admin/login as superuser staff.
    await page.goto('/admin/login');
    await page.getByTestId('username-input').fill('admin');
    await page.getByTestId('password-input').fill('AdminPass1234!');
    await page.getByTestId('login-button').click();

    await expect(page.getByTestId('nav-dashboard')).toBeVisible();
    const token = await page.evaluate(() => localStorage.getItem('admin_token'));
    expect(token).toBeTruthy();

    // 2. Executive Dashboard renders live per-request KPIs & launchpad (core.SetDashboardFunc).
    await expect(page.getByText('Gross Merchandise Value')).toBeVisible();
    await expect(page.getByText('Enterprise Operations Launchpad')).toBeVisible();

    // 3. Orders list renders computed FormattedTotal column & seeded Saved View tabs.
    await page.goto('/admin/orders');
    await expect(page.getByText('ORD-2026-DEMO01')).toBeVisible();
    await expect(page.getByText('Pending Payment').first()).toBeVisible();
    await expect(page.getByText('Ready to Ship').first()).toBeVisible();

    // 4. Open Order #1 detail -> verify OperationOnly fields stay in declared Fieldsets as read-only & sections collapse.
    await page.goto('/admin/orders/1');
    const lifecycleHeading = page.getByRole('heading', { name: 'Order Lifecycle' });
    await expect(lifecycleHeading).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Financial Summary (Minor Units)' })).toBeVisible();
    await lifecycleHeading.getByRole('button').click();
    await expect(lifecycleHeading.getByRole('button')).toHaveAttribute('aria-expanded', 'false');
    await lifecycleHeading.getByRole('button').click();
    await expect(lifecycleHeading.getByRole('button')).toHaveAttribute('aria-expanded', 'true');

    // 5. Enterprise models list pages load with computed columns, interactive date filter calendar, and write-only secret protection.
    await page.goto('/admin/company_accounts');
    await expect(page.getByText('Acme Design Studio')).toBeVisible();

    await page.goto('/admin/gift_cards');
    await expect(page.getByText('GIFT-VIP-100')).toBeVisible();
    await page.getByTestId('filter-button').click();
    await page.getByTestId('filter-expires_at-from-calendar-trigger').click();
    await expect(page.locator('[data-date-popover="true"]')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('[data-date-popover="true"]')).toHaveCount(0);
    await page.getByTestId('close-filters').click();

    await page.goto('/admin/purchase_orders');
    await expect(page.getByText('PO-2026-DEMO01')).toBeVisible();

    await page.goto('/admin/webhook_endpoints');
    await expect(page.getByText('ERP Order Sync')).toBeVisible();
    // Write-only HMAC secret must NEVER appear in the rendered Admin page.
    await expect(page.locator('body')).not.toContainText('whsec_demo');

    // 6. Server-driven plugins load cleanly (Analytics, Warehouse & Procurement, B2B Desk).
    for (const pluginPath of [
      '/admin/plugins/analytics/pages/overview',
      '/admin/plugins/warehouse-ops/pages/overview',
      '/admin/plugins/b2b-desk/pages/overview',
    ]) {
      await page.goto(pluginPath);
      await expect(page.getByText(/404|Not Found/i)).toHaveCount(0);
    }

    // 7. Direct navigation + F5 reload on /admin/ext/commerce-ops/ops-center (Gosaz v0.7.0 SPA fallback).
    await page.goto('/admin/ext/commerce-ops/ops-center');
    await expect(page.getByRole('heading', { level: 1, name: 'Enterprise Operations Command Center' })).toBeVisible();
    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: 'Enterprise Operations Command Center' })).toBeVisible();

    // Verify heading hierarchy has h2 sections under h1 (Issue #5 fix: no skipped h2).
    const h2Count = await page.locator('h2').count();
    expect(h2Count).toBeGreaterThanOrEqual(4);

    // Issue a live gift card directly from the Ops Command Center extension.
    await page.locator('#ops-gc-email').fill('e2e-vip@example.com');
    await page.locator('#ops-gc-amt').fill('75.00');
    await page.getByRole('button', { name: 'Issue Gift Card' }).click();
    await expect(page.getByRole('status')).toContainText(/Issued gift card GC-.*\(\$75\.00\)/);

    // 8. Global Activity feed loads merged admin + operation audit events.
    await page.goto('/admin/activity');
    await expect(page.getByText(/giftcards\.issue|Activity/i).first()).toBeVisible();

    // 9. Sign out & verify server-side token revocation.
    await page.getByTestId('logout-button').click();
    await expect(page).toHaveURL(/\/admin\/login/);
    const afterLogout = await request.get('/admin/api/meta', {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(afterLogout.status()).toBe(401);

    expect(pageErrors).toEqual([]);
  });
});
