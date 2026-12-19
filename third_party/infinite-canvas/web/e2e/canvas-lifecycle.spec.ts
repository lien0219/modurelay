import { expect, test, type Page } from "@playwright/test";

const APP_BASE = "/infinite-canvas";

test("canvas project persists across reload and project switching", async ({ page }) => {
    await page.goto(`${APP_BASE}/canvas`);
    const create = page.getByRole("button", { name: /New canvas|新建画布/ }).last();
    await expect(create).toBeEnabled();
    await create.click();
    await expect(page).toHaveURL(/\/infinite-canvas\/canvas\/[^/?#]+/);
    const firstProjectUrl = page.url();

    await page.reload();
    await expect(page).toHaveURL(firstProjectUrl);
    await expect(page.getByRole("button", { name: /Open canvas menu|打开画布菜单/ })).toBeVisible();

    await page.getByRole("button", { name: /Open canvas menu|打开画布菜单/ }).click();
    await page.getByRole("menuitem", { name: /New canvas|新建画布/ }).click();
    await expect(page).toHaveURL(/\/infinite-canvas\/canvas\/[^/?#]+/);
    expect(page.url()).not.toBe(firstProjectUrl);

    await page.getByRole("button", { name: /Open canvas menu|打开画布菜单/ }).click();
    await page.getByRole("menuitem", { name: /My Canvases|我的画布/ }).click();
    await expect(page).toHaveURL(/\/infinite-canvas\/canvas\/?$/);
});

test("video generation can be canceled and a pending task resumes after reload", async ({ page }) => {
    await seedMockProvider(page);
    let createCount = 0;
    let pollCount = 0;
    let gatewayProxyCount = 0;
    const sessionToken = "e2e-modurelay-session";

    // Exercise either direct provider traffic or the authenticated gateway
    // proxy used by the integrated bundle in the release image.
    await page.route(/(?:^https:\/\/mock\.example\/|\/api\/v1\/canvas\/upstream$)/, async (route) => {
        const request = route.request();
        const upstream = request.headers()["x-canvas-upstream-url"];
        if (upstream) {
            expect(request.headers().authorization).toBe(`Bearer ${sessionToken}`);
            expect(request.headers()["x-canvas-provider-authorization"]).toBe("Bearer e2e-key");
            expect(new URL(upstream).origin).toBe("https://mock.example");
            gatewayProxyCount += 1;
        }
        const url = new URL(upstream || request.url());
        if (request.method() === "POST" && url.pathname === "/v1/videos") {
            createCount += 1;
            await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: `task-${createCount}`, status: "queued" }) });
            return;
        }
        if (request.method() === "GET" && /\/v1\/videos\/task-/.test(url.pathname)) {
            pollCount += 1;
            await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ id: url.pathname.split("/").pop(), status: "processing" }) });
            return;
        }
        await route.fulfill({ status: 404, contentType: "application/json", body: "{}" });
    });

    await page.goto(`${APP_BASE}/video`);
    const prompt = page.getByPlaceholder(/camera movement|镜头运动/);
    await prompt.fill("E2E video lifecycle");
    await page.getByRole("button", { name: /Generate|开始生成/ }).click();
    await expect(page.getByRole("button", { name: /Cancel generation|取消生成/ })).toBeVisible();
    await expect.poll(() => pollCount).toBeGreaterThan(0);

    await page.getByRole("button", { name: /Cancel generation|取消生成/ }).click();
    await expect(page.getByRole("button", { name: /Generate|开始生成/ })).toBeVisible();

    await prompt.fill("E2E resume lifecycle");
    await page.getByRole("button", { name: /Generate|开始生成/ }).click();
    await expect.poll(() => createCount).toBeGreaterThanOrEqual(2);
    await page.reload();
    await expect.poll(() => pollCount).toBeGreaterThan(1);
    await expect(page.getByRole("button", { name: /Cancel generation|取消生成/ })).toBeVisible();
    await page.getByRole("button", { name: /Cancel generation|取消生成/ }).click();
    if (process.env.E2E_EXPECT_MODURELAY_PROXY === "true") {
        expect(gatewayProxyCount).toBeGreaterThan(0);
    }
});

test("local storage diagnostics are available", async ({ page }) => {
    await page.goto(`${APP_BASE}/config`);
    await page.getByRole("tab", { name: /Local storage|本地存储/ }).click();
    await expect(page.getByText(/IndexedDB storage usage|IndexedDB 存储使用情况/)).toBeVisible();
    await expect(page.getByRole("button", { name: /Clean old history|清理过期记录/ })).toBeVisible();
});

async function seedMockProvider(page: Page) {
    await page.goto(`${APP_BASE}/config`);
    await page.evaluate(() => {
        const persisted = {
            state: {
                config: {
                    channelMode: "local",
                    baseUrl: "https://mock.example",
                    apiKey: "e2e-key",
                    apiFormat: "openai",
                    channels: [{ id: "default", name: "E2E", baseUrl: "https://mock.example", apiKey: "e2e-key", apiFormat: "openai", models: [
                        { name: "gpt-image-2", capability: "image" },
                        { name: "grok-imagine-video", capability: "video", requestProfile: "xai-json" },
                        { name: "gpt-5.5", capability: "text" },
                    ] }],
                    model: "default::gpt-image-2",
                    imageModel: "default::gpt-image-2",
                    videoModel: "default::grok-imagine-video",
                    textModel: "default::gpt-5.5",
                    models: ["default::gpt-image-2", "default::grok-imagine-video", "default::gpt-5.5"],
                },
            },
            version: 0,
        };
        window.localStorage.setItem("infinite-canvas:ai_config_store", JSON.stringify(persisted));
        window.localStorage.setItem("auth_token", "e2e-modurelay-session");
        window.localStorage.setItem("auth_user", JSON.stringify({ id: "e2e-user" }));
    });
    await page.reload();
}
